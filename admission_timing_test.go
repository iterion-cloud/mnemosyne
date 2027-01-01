//go:build federation && linux && go1.26

package mnemosyne

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mnemosyne/internal/federation"
)

// A writer marks the handler's first attempt to send a response. This is
// distinct from the client's observation, which includes transport latency.
type firstWrite struct {
	http.ResponseWriter
	at time.Time
}

func (w *firstWrite) WriteHeader(code int) {
	if w.at.IsZero() {
		w.at = time.Now()
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *firstWrite) Write(p []byte) (int, error) {
	if w.at.IsZero() {
		w.at = time.Now()
	}
	return w.ResponseWriter.Write(p)
}

type readTiming struct {
	side, stage        string
	revokeAt, resumeAt time.Duration
	want               int
}

// Explicit opt-in. The second fixture must be a different disposable database.
// Each sample has an independent subject, space, admission and pair of servers.
func TestF2RevocationTiming(t *testing.T) {
	if os.Getenv("TEST_F2_WINDOW") != "yes" {
		t.Skip("requires two isolated FDB fixtures")
	}
	a, b := timingStores(t)
	const ms = time.Millisecond
	for _, tc := range []readTiming{
		{"A", "staged", 0, 0, 403},
		{"B", "before-status", 0, 0, 403},
		{"B", "staged", 0, 0, 200},
		{"A", "committed", 0, 0, 200},
		{"A", "committed", 0, 4950 * ms, 200},
		{"B", "committed", 0, 4950 * ms, 200},
		{"A", "committed", 0, 5050 * ms, 503},
		{"B", "committed", 0, 5050 * ms, 503},
		{"A", "committed", 4500 * ms, 5050 * ms, 503},
		{"B", "committed", 4500 * ms, 5050 * ms, 503},
		{"B", "slow-status", 0, 3200 * ms, 503},
	} {
		t.Run(fmt.Sprintf("%s/%s/%d/%d", tc.side, tc.stage, tc.revokeAt.Milliseconds(), tc.resumeAt.Milliseconds()), func(t *testing.T) {
			t.Parallel()
			tc.measure(t, newTimingPair(t, a, b, 0))
		})
	}
}

func timingEndpoint(t *testing.T, h http.Handler) (string, *http.Client) {
	srv := timingServer(t, h)
	return strings.TrimPrefix(srv.URL, "https://"), timingClient(t, srv.Certificate())
}

func timingServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.Version != tls.VersionTLS13 || r.TLS.CurveID != tls.SecP384r1MLKEM1024 {
			t.Error("unexpected transport")
			w.WriteHeader(503)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func timingClient(t *testing.T, certificate *x509.Certificate) *http.Client {
	t.Helper()
	return timingTrustedClient(t, certificate, federation.PeerHTTPClient)
}

func timingStatusClient(t *testing.T, certificate *x509.Certificate) *http.Client {
	t.Helper()
	return timingTrustedClient(t, certificate, statusClient)
}

func timingTrustedClient(t *testing.T, certificate *x509.Certificate, makeClient func(string) (*http.Client, bool)) *http.Client {
	t.Helper()
	client, ok := makeClient("")
	if !ok {
		t.Fatal("test transport unavailable")
	}
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func timingStores(t *testing.T) (Store, Store) {
	a, b := testStore(t), testStoreAt(t, "fdbb")
	for _, db := range []Store{a, b} {
		f2Admin(t, db, "", "init")
	}
	f2Admin(t, a, "", "federation", "epoch", "-", strings.Repeat("a", 32))
	f2Admin(t, b, "", "federation", "epoch", "-", strings.Repeat("b", 32))
	return a, b
}

type timingReader struct {
	g               agreement
	visit, revision string
}

func newTimingReader(t *testing.T, a, b Store) timingReader {
	var id [16]byte
	rand.Read(id[:])
	g := fdbAgreement(fmt.Sprintf("%x", id), rand.Text(), time.Now())
	g.Subject = rand.Text()
	visit := rand.Text() + rand.Text()
	f2Admin(t, b, fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text()+rand.Text()))), "agent", "add", g.Subject, "--digest-file", "-")
	f2Admin(t, b, string(pack(g)), "federation", "sponsor", "-")
	acceptFDBAgreement(t, a, g, sha256.Sum256([]byte(visit)))
	d := desk{t: t, s: Service{DB: a}, space: g.Space}
	revision := d.note("p", "b", "sample")

	return timingReader{g, visit, revision}
}

type timingResult struct {
	code        int
	end         time.Time
	valid       bool
	interrupted bool // No HTTP response received. Never evidence of revocation.
}

func (reader timingReader) request(ctx context.Context, sites *timingPair) timingResult {
	g, visit, revision := reader.g, reader.visit, reader.revision
	r, err := http.NewRequestWithContext(ctx, "POST", "https://"+sites.host+federation.KnowledgePathV2, bytes.NewReader(pack(Input{Space: g.Space, Page: "p", Block: "b", Action: "read"})))
	if err != nil {
		return timingResult{}
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+visit)
	r.Header.Set(federation.OriginHeader, g.Origin)
	r.Header.Set(federation.AdmissionHeader, g.ID)
	if sites.audit != nil {
		if a := tracedAttempt(ctx); a != nil {
			r.Header.Set(attemptHeader, a.id)
		}
	}
	resp, err := sites.client.Do(r)
	if err != nil {
		return timingResult{end: time.Now(), interrupted: resp == nil}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	end := time.Now()
	if err != nil {
		return timingResult{}
	}
	valid := len(data) == 0
	if resp.StatusCode == 200 {
		var out struct {
			Space, Page, Block string
			Current            Snapshot
		}
		valid = json.Unmarshal(data, &out) == nil && out.Space == g.Space && out.Page == "p" && out.Block == "b" && out.Current.ID == revision && out.Current.Text == "sample"
	}
	return timingResult{code: resp.StatusCode, end: end, valid: valid}
}

// One pair of handlers per profile. All readers share the actual F2 limits,
// pool of peer connections and databases. Only designated reads get a barrier.
type timingPair struct {
	a, b              Store
	host, sponsorHost string
	client            *http.Client
	rtt               time.Duration
	probes            sync.Map         // admission ID -> *readProbe
	route             *replicaRoutes   // nil for the single-server experiments
	queue             *proxyQueueStats // only on instrumented surviving A replicas
	audit             *proxyAudit
	pool              *proxyPool
}

type readProbe struct {
	stage                   string
	ctx                     context.Context
	paused, resume          chan struct{}
	sent                    chan time.Time
	started                 atomic.Bool
	calls                   atomic.Int32
	auth                    sync.Once
	lower, upper, committed time.Time
}

func (p *readProbe) pause(ctx context.Context) {
	select {
	case p.paused <- struct{}{}:
	case <-p.ctx.Done():
		return
	case <-ctx.Done():
		return
	}
	select {
	case <-p.resume:
	case <-p.ctx.Done():
	case <-ctx.Done():
	}
}

func (s *timingPair) probe(id string) *readProbe {
	v, _ := s.probes.Load(id)
	p, _ := v.(*readProbe)
	return p
}

// Identify the admission from the same key the production transaction reads.
// The second HTTP request may overlap the first but cannot reset its clock.
type timedTx struct {
	Tx
	sites  *timingPair
	probe  *readProbe
	staged bool
}

func (tx *timedTx) Get(k string) ([]byte, error) {
	if id, ok := strings.CutPrefix(k, decisionPrefix); ok {
		tx.probe = tx.sites.probe(id)
	}
	return tx.Tx.Get(k)
}
func (tx *timedTx) Put(k string, v []byte) {
	if strings.HasPrefix(k, receiptPrefix) {
		tx.staged = true
	}
	tx.Tx.Put(k, v)
}

type timedStore struct {
	Store
	sites *timingPair
}

func (s timedStore) Update(fn func(Tx) error) error {
	var tr *timedTx
	err := s.Store.Update(func(tx Tx) error {
		tr = &timedTx{Tx: tx, sites: s.sites}
		if err := fn(tr); err != nil {
			return err
		}
		if p := tr.probe; p != nil && tr.staged && p.stage == "staged" {
			p.pause(p.ctx)
		}
		return nil
	})
	if err == nil && tr != nil && tr.probe != nil {
		p := tr.probe
		if !tr.staged {
			p.auth.Do(func() { p.lower = time.Now() })
		} else {
			p.committed = time.Now()
			if p.stage == "committed" {
				p.pause(p.ctx)
			}
		}
	}
	return err
}

func newTimingPair(t *testing.T, a, b Store, rtt time.Duration) *timingPair {
	return newTimingGroup(t, a, b, rtt, 1)[0]
}

func newTimingGroup(t *testing.T, a, b Store, rtt time.Duration, count int) []*timingPair {
	origin, sponsor := strings.Repeat("a", 32), strings.Repeat("b", 32)
	pair := rand.Text() + rand.Text()
	group := make([]*timingPair, count)
	clients := make([]*http.Client, count)
	for i := range group {
		s := &timingPair{a: a, b: b, rtt: rtt}
		if i != 0 {
			// Different client handles, same FoundationDB cluster at each site.
			s.a, s.b = testStoreAt(t, "fdb"), testStoreAt(t, "fdbb")
		}
		server := timingServer(t, sponsorHandler(t, s.b, origin, sponsor, pair))
		s.sponsorHost = server.Listener.Addr().String()
		clients[i] = timingStatusClient(t, server.Certificate())
		group[i] = s
	}
	for i, s := range group {
		if count > 1 {
			s.route = &replicaRoutes{nodes: group, index: i, answers: make([]atomic.Int64, count)}
		}
		s.startOrigin(t, clients[i], origin, sponsor, pair)
	}
	return group
}

func (s *timingPair) startOrigin(t *testing.T, peer *http.Client, origin, sponsor, pair string) {
	s.host, s.client = timingEndpoint(t, s.originHandler(t, peer, origin, sponsor, pair))
}

func sponsorHandler(t *testing.T, db Store, origin, sponsor, pair string) http.Handler {
	target := federated{Service{DB: db}, &peers{origin: sponsor, witness: f2File(t, []byte(sponsor)), callers: map[string][32]byte{origin: sha256.Sum256([]byte(pair))}}}
	return target.handler()
}

func (s *timingPair) originHandler(t *testing.T, peer *http.Client, origin, sponsor, pair string) http.Handler {
	transport := peer.Transport
	s.pool.configure(t, transport.(*http.Transport))
	peer.Transport = peerRoundTrip(func(r *http.Request) (*http.Response, error) {
		return s.exchange(s.pool.count(r), transport)
	})
	t.Cleanup(transport.(*http.Transport).CloseIdleConnections)
	host := federated{Service{DB: timedStore{s.a, s}}, &peers{origin: origin, witness: f2File(t, []byte(origin)), sponsors: map[string]sponsorPeer{sponsor: {host: s.sponsorHost, token: pair, client: peer}}}}
	gate := newReadGate()
	if s.queue != nil {
		s.queue.gate = gate
		gate.observe = s.queue.observe
	}
	h := host.handlerWithGate(gate)
	if s.audit != nil {
		h = s.audit.origin(s.route.index, h)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := s.probe(r.Header.Get(federation.AdmissionHeader))
		if p != nil && p.started.CompareAndSwap(false, true) {
			sw := &firstWrite{ResponseWriter: w}
			h.ServeHTTP(sw, r)
			p.sent <- sw.at
			return
		}
		h.ServeHTTP(w, r)
	})
}

// Add delay on each leg of the real status call, within its actual deadline.
// The return barrier is after B's response headers but before A sees them.
func (s *timingPair) exchange(r *http.Request, transport http.RoundTripper) (*http.Response, error) {
	upper := time.Now()
	body, err := r.GetBody()
	if err != nil {
		return nil, err
	}
	var check statusRequest
	err = json.NewDecoder(body).Decode(&check)
	body.Close()
	if err != nil {
		return nil, err
	}
	p := s.probe(check.Agreement.ID)
	first := p != nil && p.calls.Add(1) == 1
	if first {
		p.upper = upper
	}
	delay := func() error {
		if s.rtt > 0 && (s.route == nil || !s.route.restored.Load()) {
			select {
			case <-time.After(s.rtt / 2):
			case <-r.Context().Done():
			}
		}
		return r.Context().Err()
	}
	a := tracedAttempt(r.Context())
	if a != nil {
		r = a.traceStatus(r)
		defer a.statusDone(r.Context())
	}
	err = delay()
	if a != nil {
		a.mark(&a.outEnd)
	}
	if err != nil {
		return nil, err
	}
	if first && p.stage == "before-status" {
		p.pause(r.Context())
	}
	var resp *http.Response
	if s.route == nil {
		resp, err = transport.RoundTrip(r)
	} else {
		resp, err = s.route.send(r, transport, p != nil, check.Agreement.ID)
	}
	if a != nil && resp != nil {
		a.headers(resp.StatusCode)
	}
	if err != nil {
		return nil, err
	}
	if first && (p.stage == "return" || p.stage == "slow-status") && resp.StatusCode == 200 {
		p.pause(r.Context())
	}
	if err := delay(); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp, nil
}

func (tc readTiming) measure(t *testing.T, sites *timingPair) {
	tc.attempt(t, sites, nil)
}

// Only the packet-loss experiment accepts an empty peer timeout. Report
// the original observation even if a later read confirms the withdrawal.
// A timeout before the barrier cannot count as an in-flight withdrawal.
func (tc readTiming) attempt(t *testing.T, sites *timingPair, record func(timingReader, int, int)) bool {
	reader := newTimingReader(t, sites.a, sites.b)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	p := &readProbe{stage: tc.stage, ctx: ctx, paused: make(chan struct{}, 1), resume: make(chan struct{}), sent: make(chan time.Time, 1)}
	sites.probes.Store(reader.g.ID, p)
	defer sites.probes.Delete(reader.g.ID)
	next := sites
	var routing string
	if d := sites.route; d != nil {
		next = d.nodes[(d.index+1)%len(d.nodes)]
		next.probes.Store(reader.g.ID, p)
		defer next.probes.Delete(reader.g.ID)
		routing = fmt.Sprintf(" origin=%d follow=%d", d.index, next.route.index)
	}
	request := func(node *timingPair) <-chan timingResult {
		done := make(chan timingResult, 1)
		go func() { done <- reader.request(ctx, node) }()
		return done
	}
	begin := time.Now()
	done := request(sites)
	select {
	case <-p.paused:
	case early := <-done:
		if record != nil && early.code == 503 && early.valid && early.end.Sub(begin) >= 3*time.Second {
			t.Logf("F2_NO_BARRIER side=%s stage=%s rtt_ms=%d http=503%s", tc.side, tc.stage, sites.rtt.Milliseconds(), routing)
			return false
		}
		t.Fatalf("read completed before barrier: HTTP %d", early.code)
	case <-ctx.Done():
		t.Fatal("missing barrier")
	}
	lower, upper := p.lower, p.upper
	if lower.IsZero() || upper.Before(lower) {
		t.Fatal("invalid clock bracket")
	}
	db := sites.a
	if tc.side == "B" {
		db = sites.b
	}
	time.Sleep(time.Until(upper.Add(tc.revokeAt)))
	command := time.Now()
	f2Admin(t, db, "", "federation", "withdraw", reader.g.ID)
	ack := time.Now()
	// Use a different request for the immediate post-withdrawal probe. Its
	// latency includes scheduling, the HTTPS exchange and reading to EOF.
	if tc.resumeAt == 0 {
		close(p.resume)
	}
	follow := request(next)
	if tc.resumeAt != 0 {
		time.Sleep(time.Until(upper.Add(tc.resumeAt)))
		close(p.resume)
	}
	first, fresh := <-done, <-follow
	peerTimeout := record != nil && first.code == 503 && (tc.stage == "return" || tc.stage == "before-status")
	nextTimeout := record != nil && tc.side == "B" && fresh.code == 503 && fresh.end.Sub(ack) >= 3*time.Second
	if (first.code != tc.want && !peerTimeout) || !first.valid || (fresh.code != 403 && !nextTimeout) || !fresh.valid {
		t.Fatalf("in-flight HTTP %d, want %d; next HTTP %d; bodies valid %t/%t", first.code, tc.want, fresh.code, first.valid, fresh.valid)
	}
	var write time.Time
	select {
	case write = <-p.sent:
	case <-ctx.Done():
		t.Fatal("missing response timestamp")
	}
	if write.Before(ack) || first.end.Before(write) || fresh.end.Before(ack) {
		t.Fatal("invalid withdrawal ordering")
	}
	// A separate end-to-end laboratory target, not the server's clock.
	if fresh.end.Sub(ack) >= 5*time.Second {
		t.Fatal("post-withdrawal denial took at least five seconds")
	}
	committed := p.committed
	if tc.stage == "committed" && (committed.IsZero() || !committed.Before(command)) {
		t.Fatal("expected prior commit")
	}
	if (tc.stage == "staged" || tc.stage == "return") && tc.side == "B" && !peerTimeout && (committed.IsZero() || committed.Before(ack)) {
		t.Fatal("expected subsequent commit")
	}
	if (tc.want == 403 || tc.stage == "slow-status" || peerTimeout) && !committed.IsZero() {
		t.Fatal("refusal committed a read")
	}
	if tc.revokeAt > 0 && ack.Sub(lower) >= 5*time.Second {
		t.Fatal("withdrawal missed the decision window")
	}
	if tc.resumeAt > 0 && tc.stage == "committed" && write.Sub(upper) < tc.resumeAt {
		t.Fatal("early release")
	}
	if first.code == 200 && write.Sub(lower) >= 5*time.Second {
		t.Fatal("cannot confirm a timely success")
	}
	if tc.resumeAt >= 5*time.Second && write.Sub(upper) < 5*time.Second {
		t.Fatal("did not exercise expiry")
	}
	if (tc.stage == "slow-status" || peerTimeout) && (write.Sub(lower) < 3*time.Second || write.Sub(upper) >= 5*time.Second) {
		t.Fatal("unexpected peer timeout")
	}
	if p.calls.Load() != map[string]int32{"A": 1, "B": 2}[tc.side] {
		t.Fatalf("unexpected peer calls: %d", p.calls.Load())
	}
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	t.Logf("F2_TIMING side=%s stage=%s revoke_ms=%d hold_ms=%d http=%d withdraw_ms=%.3f next_ms=%.3f pending_ms=%.3f age_ms=%.3f bracket_ms=%.3f delivery_ms=%.3f rtt_ms=%d next_http=%d ack_age_ms=%.3f%s",
		tc.side, tc.stage, tc.revokeAt.Milliseconds(), tc.resumeAt.Milliseconds(), first.code,
		ms(ack.Sub(command)), ms(fresh.end.Sub(ack)), ms(write.Sub(ack)), ms(write.Sub(lower)), ms(upper.Sub(lower)), ms(first.end.Sub(write)), sites.rtt.Milliseconds(), fresh.code, ms(ack.Sub(lower)), routing)
	if record != nil {
		record(reader, first.code, fresh.code)
	}
	return true
}
