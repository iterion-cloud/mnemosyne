//go:build federation && linux && go1.26

package mnemosyne

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Keep both ports reserved while the replicas start with their final targets.
func reserveLB(t *testing.T) (frontA, frontB string, release func()) {
	t.Helper()
	var listeners []net.Listener
	release = sync.OnceFunc(func() {
		for _, ln := range listeners {
			ln.Close()
		}
	})
	t.Cleanup(release)
	for range 2 {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal("cannot reserve HAProxy port")
		}
		listeners = append(listeners, ln)
	}
	return listeners[0].Addr().String(), listeners[1].Addr().String(), release
}

type testLB struct {
	socket  string
	servers map[string]bool
}

type lbStat struct {
	status                                 string
	current, sessions, bin, bout, failures int64
}

func startLB(t *testing.T, frontA, frontB string, a, b []string) *testLB {
	t.Helper()
	// Keep the socket path short even for deeply nested subtests.
	dir, err := os.MkdirTemp("/tmp", "f2-lb-")
	if err != nil {
		t.Fatal("cannot create private HAProxy directory")
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	lb := &testLB{socket: filepath.Join(dir, "stats"), servers: map[string]bool{}}
	var cfg strings.Builder
	fmt.Fprintf(&cfg, `global
    nbthread 1
    stats socket %s mode 600 level user
defaults
    mode tcp
    option contstats
    retries 0
    timeout connect 1500ms
    timeout client 30s
    timeout server 30s
`, lb.socket)
	checkAddr := func(addr string) {
		endpoint, err := netip.ParseAddrPort(addr)
		if err != nil || endpoint.Addr().String() != "127.0.0.1" || endpoint.Port() == 0 {
			t.Fatal("expected loopback HAProxy endpoint")
		}
	}
	listen := func(side, front string, servers []string) {
		checkAddr(front)
		if len(servers) == 0 {
			t.Fatal("empty HAProxy backend")
		}
		fmt.Fprintf(&cfg, "listen site%s\n    bind %s\n    balance leastconn\n", side, front)
		for i, addr := range servers {
			checkAddr(addr)
			name := fmt.Sprintf("%s%d", side, i)
			lb.servers[name] = true
			fmt.Fprintf(&cfg, "    server %s %s check inter 200ms fall 3 rise 2\n", name, addr)
		}
	}
	listen("A", frontA, a)
	listen("B", frontB, b)
	path := filepath.Join(dir, "haproxy.cfg")
	if os.WriteFile(path, []byte(cfg.String()), 0600) != nil {
		t.Fatal("cannot write private HAProxy configuration")
	}
	cmd := exec.Command("haproxy", "-db", "-f", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		t.Fatalf("cannot start HAProxy: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-exited
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err := lb.readStats(true)
		if err == nil {
			return lb
		}
		if time.Now().After(deadline) {
			t.Fatalf("HAProxy startup timed out: %v", err)
		}
		select {
		case <-exited:
			t.Fatal("HAProxy exited during startup")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (lb *testLB) stats() (map[string]lbStat, error) {
	return lb.readStats(false)
}

func (lb *testLB) readStats(starting bool) (map[string]lbStat, error) {
	conn, err := net.DialTimeout("unix", lb.socket, time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(conn, "show stat\n"); err != nil {
		return nil, err
	}
	reader := csv.NewReader(io.LimitReader(conn, 1<<20))
	reader.FieldsPerRecord = -1 // Ignore optional trailing fields.
	rows, err := reader.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, errors.New("invalid HAProxy statistics CSV")
	}
	columns := map[string]int{}
	for i, key := range rows[0] {
		columns[key] = i
	}
	width := 0
	for _, key := range []string{"svname", "status", "check_status", "scur", "stot", "bin", "bout", "chkfail"} {
		index, ok := columns[key]
		if !ok {
			return nil, fmt.Errorf("missing HAProxy column %s", key)
		}
		width = max(width, index+1)
	}
	stats := make(map[string]lbStat, len(lb.servers))
	for _, row := range rows[1:] {
		if len(row) < width {
			return nil, errors.New("short HAProxy statistics row")
		}
		name := row[columns["svname"]]
		if !lb.servers[name] {
			continue
		}
		status := row[columns["status"]]
		// UP is also the initial state, before the first active TCP check.
		if starting && (status != "UP" || row[columns["check_status"]] != "L4OK") {
			return nil, fmt.Errorf("waiting for successful HAProxy check on %s", name)
		}
		var s lbStat
		s.status, _, _ = strings.Cut(status, " ")
		for key, dst := range map[string]*int64{
			"scur": &s.current, "stot": &s.sessions, "bin": &s.bin, "bout": &s.bout, "chkfail": &s.failures,
		} {
			*dst, err = strconv.ParseInt(row[columns[key]], 10, 64)
			if err != nil || *dst < 0 {
				return nil, fmt.Errorf("invalid HAProxy counter %s on %s", key, name)
			}
		}
		stats[name] = s
	}
	if len(stats) != len(lb.servers) {
		return nil, errors.New("missing HAProxy server statistics")
	}
	return stats, nil
}
