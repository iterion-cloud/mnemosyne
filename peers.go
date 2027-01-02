package mnemosyne

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"mnemosyne/internal/citation"
	"mnemosyne/internal/federation"
	"mnemosyne/internal/strictjson"
)

const (
	statusPath         = "/v2/admission/status"
	statusLimit        = 4096
	statusAllowTimeout = 3 * time.Second
	statusDenyTimeout  = 4 * time.Second
	statusIdlePerHost  = federatedReads // retain one wave per sponsor
	decisionWindow     = 5 * time.Second
	clockMargin        = time.Second
)

// All routing decisions come from the operator, never from a reader or
// the remote registry. A site may play either role, or both, independently.
type peerConfig struct {
	OriginFile string `json:"origin_file"`
	Sponsors   []struct {
		Origin    string `json:"origin"`
		Host      string `json:"host"`
		TokenFile string `json:"token_file"`
		Exchange  string `json:"exchange,omitempty"`
	} `json:"sponsors"`
	Callers []struct {
		Origin     string `json:"origin"`
		DigestFile string `json:"digest_file"`
	} `json:"callers"`
}

type sponsorPeer struct {
	host, token string
	client      *http.Client
	recovery    *statusRecovery
}

type peers struct {
	origin, witness string
	sponsors        map[string]sponsorPeer
	callers         map[string][32]byte
}

func privateLine(path string) string {
	b, ok := federation.PrivateFile(path, 4096)
	if !ok {
		return ""
	}
	return strings.TrimSuffix(string(b), "\n")
}

// The operator rotates this file outside the restored database. A running
// replica with a stale configuration must stop serving F2 on a mismatch.
func (p *peers) current() bool {
	return p.origin == privateLine(p.witness) && citation.ValidOrigin(p.origin)
}

var badPeers = errors.New("invalid federation configuration")
var serviceToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]{43,512}={0,2}$`)

// A sponsor has a dedicated transport. Reader clients keep their own limits.
func statusClient(exchange string) (*http.Client, bool) {
	client, ok := federation.PeerHTTPClient(exchange)
	if !ok {
		return nil, false
	}
	tr := client.Transport.(*http.Transport)
	tr.MaxIdleConnsPerHost = statusIdlePerHost
	// A dial may outlive its request. Keep room for a second wave while
	// the first is still opening. Neither the handler nor idle limit grows.
	tr.MaxConnsPerHost = 2 * federatedReads
	tr.DialContext = (&net.Dialer{Timeout: statusDialTimeout}).DialContext
	tr.TLSHandshakeTimeout = statusDialTimeout
	return client, true
}

func loadPeers(path string) (*peers, error) {
	b, ok := federation.PrivateFile(path, 64<<10)
	var cfg peerConfig
	if !ok || !strictjson.Decode(b, &cfg) || len(cfg.Sponsors)+len(cfg.Callers) == 0 {
		return nil, badPeers
	}
	p := &peers{origin: privateLine(cfg.OriginFile), witness: cfg.OriginFile, sponsors: map[string]sponsorPeer{}, callers: map[string][32]byte{}}
	if !citation.ValidOrigin(p.origin) {
		return nil, badPeers
	}
	used := map[[32]byte]bool{}
	hosts := map[string]bool{}
	for _, s := range cfg.Sponsors {
		h, ok := statusClient(s.Exchange)
		token := privateLine(s.TokenFile)
		digest := sha256.Sum256([]byte(token))
		if !ok || !citation.ValidOrigin(s.Origin) || s.Origin == p.origin || p.sponsors[s.Origin].client != nil ||
			!federation.ValidHost(s.Host) || hosts[s.Host] || !serviceToken.MatchString(token) || used[digest] {
			return nil, badPeers
		}
		hosts[s.Host], used[digest] = true, true
		p.sponsors[s.Origin] = sponsorPeer{host: s.Host, token: token, client: h, recovery: new(statusRecovery)}
	}
	for _, c := range cfg.Callers {
		raw, err := hex.DecodeString(privateLine(c.DigestFile))
		_, duplicate := p.callers[c.Origin]
		if err != nil || len(raw) != 32 || !citation.ValidOrigin(c.Origin) || c.Origin == p.origin || duplicate || used[[32]byte(raw)] {
			return nil, badPeers
		}
		used[[32]byte(raw)] = true
		p.callers[c.Origin] = [32]byte(raw)
	}
	return p, nil
}

// The sponsor never receives the reader's credential, page, block or query.
type statusRequest struct {
	Agreement agreement `json:"agreement"`
	Request   string    `json:"request"`
}
type permission struct {
	Check    statusRequest `json:"check"`
	Decision string        `json:"decision"`
	At       string        `json:"at"`
}

var unavailable = refusal{503, "federation unavailable"}

func (p sponsorPeer) confirm(ctx context.Context, check statusRequest, start time.Time) error {
	// The same request may still report a refusal after the positive budget
	// expires. Neither deadline moves the start of the decision window.
	allowUntil := start.Add(statusAllowTimeout)
	parent := ctx
	ctx, cancel := context.WithDeadline(parent, start.Add(statusDenyTimeout))
	defer cancel()
	deadline, _ := ctx.Deadline() // includes an earlier caller deadline
	if ctx.Err() != nil || !time.Now().Before(allowUntil) {
		return unavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.host+statusPath, bytes.NewReader(pack(check)))
	if err != nil {
		return unavailable
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	resp, err := p.statusResponse(parent, req, start, cancel)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	now := time.Now()
	if ctx.Err() != nil || !now.Before(deadline) {
		return unavailable
	}
	if resp.StatusCode == http.StatusForbidden {
		return admissionDenied
	}
	if !now.Before(allowUntil) {
		return unavailable
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return admissionDenied
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || resp.StatusCode != 200 {
		return unavailable
	}
	// The transport owns the body and watches the original request context.
	// Cancel it at the shorter deadline even if the body never completes.
	stop := time.AfterFunc(time.Until(allowUntil), cancel)
	defer stop.Stop()
	body, err := io.ReadAll(io.LimitReader(resp.Body, statusLimit+1))
	var out permission
	if err != nil || len(body) > statusLimit || !strictjson.Decode(body, &out) || out.Check != check || out.Decision != "allow" {
		return unavailable
	}
	at, err := time.Parse(time.RFC3339Nano, out.At)
	if err != nil || at.Before(start.UTC().Add(-clockMargin)) || at.After(time.Now().UTC().Add(clockMargin)) ||
		!check.Agreement.active(at) || ctx.Err() != nil || !time.Now().Before(allowUntil) || !time.Now().Before(deadline) {
		return unavailable
	}
	return nil
}

func newCheck(g agreement) statusRequest {
	return statusRequest{Agreement: g, Request: rand.Text()}
}
