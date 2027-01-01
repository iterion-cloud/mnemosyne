//go:build federation && linux && go1.26

package mnemosyne

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"mnemosyne/internal/federation"
)

// Only the target of SIGKILL runs out of process. Synthetic configuration
// goes over a private pipe, never the command line, environment or logs.
type crashConfig struct {
	FailA bool
	Idle  int
	Pair  string
	Hold  [2]string
	RTT   time.Duration
	Hosts []string
	Root  []byte
}

type crashEvent struct {
	Host        string
	Certificate []byte
	Blocked     int
}

// Stop just before the note (A) or the authorization (B) would be written.
// Neither handler is permitted to continue after reaching the barrier.
type crashWriter struct {
	http.ResponseWriter
	req    *http.Request
	config *crashConfig
	events *json.Encoder
}

func (w crashWriter) Write(b []byte) (int, error) {
	id := w.req.Header.Get(federation.AdmissionHeader)
	if !w.config.FailA {
		var reply permission
		if json.Unmarshal(b, &reply) == nil {
			id = reply.Check.Agreement.ID
		}
	}
	for i, held := range w.config.Hold {
		if id == held {
			// A single short write per notification on the private pipe.
			w.events.Encode(crashEvent{Blocked: i + 1})
			<-w.req.Context().Done()
			return 0, w.req.Context().Err()
		}
	}
	return w.ResponseWriter.Write(b)
}

func TestF2CrashChild(t *testing.T) {
	if os.Getenv("TEST_F2_CRASH_CHILD") != "yes" {
		t.Skip("started only by TestF2Crash")
	}
	var c crashConfig
	if json.NewDecoder(io.LimitReader(os.Stdin, 16384)).Decode(&c) != nil {
		t.Fatal("missing crash configuration")
	}
	origin, sponsor := strings.Repeat("a", 32), strings.Repeat("b", 32)
	var h http.Handler
	if c.FailA {
		cert, err := x509.ParseCertificate(c.Root)
		if err != nil {
			t.Fatal("missing test certificate")
		}
		nodes := make([]*timingPair, len(c.Hosts))
		for i, addr := range c.Hosts {
			nodes[i] = &timingPair{sponsorHost: addr}
		}
		s := &timingPair{a: testStoreAt(t, "fdb"), rtt: c.RTT, sponsorHost: c.Hosts[0], pool: newProxyPool(t, c.Idle),
			route: &replicaRoutes{nodes: nodes, answers: make([]atomic.Int64, len(nodes))}}
		h = s.originHandler(t, timingStatusClient(t, cert), origin, sponsor, c.Pair)
	} else {
		h = sponsorHandler(t, testStoreAt(t, "fdbb"), origin, sponsor, c.Pair)
	}
	pipe := os.NewFile(3, "barrier")
	server := timingServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(crashWriter{w, r, &c, json.NewEncoder(pipe)}, r)
	}))
	if json.NewEncoder(pipe).Encode(crashEvent{Host: server.Listener.Addr().String(), Certificate: server.Certificate().Raw}) != nil {
		t.Fatal("startup failed")
	}
	// A normal exit cannot pass the parent's signal check.
	<-t.Context().Done()
}

type crashProcess struct {
	cmd    *exec.Cmd
	events chan crashEvent
}

func launchCrashProcess(t *testing.T, c crashConfig) (*crashProcess, crashEvent) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal("missing test executable")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal("missing control pipe")
	}
	t.Cleanup(func() { r.Close() })
	cmd := exec.Command(exe, "-test.run=^TestF2CrashChild$", "-test.timeout=2m")
	cmd.Stdin = bytes.NewReader(pack(c))
	cmd.ExtraFiles = []*os.File{w}
	cmd.Env = []string{"TEST_F2_CRASH_CHILD=yes", "TEST_FDB=yes", "TMPDIR=" + t.TempDir(), "LD_LIBRARY_PATH=/opt/fdb/usr/lib", "GORACE=halt_on_error=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	err = cmd.Start()
	w.Close()
	if err != nil {
		t.Fatal("child failed to start")
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	p := &crashProcess{cmd: cmd, events: make(chan crashEvent, 4)}
	go func() {
		defer close(p.events)
		dec := json.NewDecoder(r)
		for range 4 {
			var ev crashEvent
			if dec.Decode(&ev) != nil {
				return
			}
			p.events <- ev
		}
	}()
	select {
	case ev := <-p.events:
		addr, e := netip.ParseAddrPort(ev.Host)
		if e != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 {
			t.Fatal("invalid child test endpoint")
		}
		return p, ev
	case <-time.After(12 * time.Second):
		t.Fatal("child did not start")
	}
	return nil, crashEvent{}
}

func (p *crashProcess) kill(t *testing.T) {
	t.Helper()
	if p.cmd.Process.Kill() != nil {
		t.Fatal("failed to interrupt the test replica")
	}
	err := p.cmd.Wait()
	if err == nil || p.cmd.ProcessState == nil || p.cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatal("replica did not exit from SIGKILL")
	}
}
