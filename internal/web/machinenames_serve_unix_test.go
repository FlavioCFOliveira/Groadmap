//go:build unix

package web

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bodyOverTheWire sends GET / to the listener at addr and port naming host and
// returns the status and the body.
func bodyOverTheWire(t *testing.T, addr string, port int, host string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+net.JoinHostPort(addr, strconv.Itoa(port))+"/", nil)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Host = host
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET / naming %q: %v", host, err)
	}
	defer resp.Body.Close() //nolint:errcheck // test cleanup
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// TestServe_WithoutAllowHostNoNameLookupIsMade is SPEC/WEB.md Acceptance
// Criterion 303 through serve itself. The injected sources record every call;
// serve is started without --allow-host on a loopback bind, on an unspecified
// bind, and on a specific bind — the first non-loopback IPv4 address of an
// interface that is up, when the machine has one — and across startup and
// requests naming any host part, nothing is called and no gathering starts.
// The lookups never answer, so a startup that waited for them would take the
// full lookup timeout. The hostname is still read, for the document titles.
func TestServe_WithoutAllowHostNoNameLookupIsMade(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")
	savedSources, savedHostname := machineNameSources, serverHostname
	t.Cleanup(func() { machineNameSources, serverHostname = savedSources, savedHostname })

	src, resolver, ifaces, _ := fakeSources("devbox")
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	resolver.setBlock(block)
	sourcesCalls := make(chan struct{}, 16)
	machineNameSources = func(string) nameSources {
		sourcesCalls <- struct{}{}
		return src
	}

	binds := []string{"127.0.0.1", "0.0.0.0"}
	if specific := firstNonLoopbackIPv4(); specific != "" {
		binds = append(binds, specific)
	}
	hostname := readHostname(os.Hostname)
	for _, bind := range binds {
		port, took, stop := serveUntilAnnounced(t, options{host: bind, port: 0, portExplicit: true, noOpen: true})
		dial := bind
		if bind == "0.0.0.0" {
			dial = "127.0.0.1"
		}
		if took >= lookupTimeout {
			t.Errorf("bind %s: the startup line came %v after the start, want no wait for a lookup", bind, took)
		}
		for _, part := range []string{"attacker.example", testHostname(), "vpn-box.tailnet-x.ts.net"} {
			status, body := bodyOverTheWire(t, dial, port, net.JoinHostPort(part, strconv.Itoa(port)))
			if status != http.StatusOK {
				t.Errorf("bind %s: GET / naming %s = %d, want 200", bind, part, status)
			}
			if hostname != "" && !strings.Contains(body, "<title>Roadmaps - "+hostname+"</title>") {
				t.Errorf("bind %s: the index title does not carry the hostname %q read for the titles", bind, hostname)
			}
		}
		for _, host := range []string{"attacker.example:" + strconv.Itoa(port+1), "vpn-box.tailnet-x.ts.net"} {
			if status, _ := bodyOverTheWire(t, dial, port, host); status != http.StatusForbidden {
				t.Errorf("bind %s: GET / naming %s = %d, want 403 for its port", bind, host, status)
			}
		}
		if err := stop(); err != nil {
			t.Errorf("bind %s: serve = %v after SIGTERM, want nil", bind, err)
		}
	}

	cname, addr, host := resolver.calls()
	if len(sourcesCalls) != 0 || cname != 0 || addr != 0 || host != 0 || ifaces.gatherings() != 0 {
		t.Errorf("without --allow-host: sources built %d time(s), cname %d, addr %d, forward %d, interface enumerations %d; want all 0",
			len(sourcesCalls), cname, addr, host, ifaces.gatherings())
	}
}

// firstNonLoopbackIPv4 returns the first IPv4 address of an interface that is
// up and is not a loopback interface, or the empty string when there is none.
func firstNonLoopbackIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil && !ipnet.IP.IsLinkLocalUnicast() {
				return ipnet.IP.String()
			}
		}
	}
	return ""
}

// serveUntilAnnounced runs serve with opts on its own goroutine, stdout
// redirected to a pipe, and returns the port of the URL it announces, how long
// the announcement took, and a stop function that sends the process SIGTERM —
// safe only because serve has taken the signals over before it announces — and
// returns serve's result.
func serveUntilAnnounced(t *testing.T, opts options) (port int, took time.Duration, stop func() error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	saved := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = saved })

	began := time.Now()
	done := make(chan error, 1)
	go func() { done <- serve(opts) }()

	lines := make(chan string, 1)
	go func() {
		var sb strings.Builder
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			sb.WriteString(sc.Text())
			if json.Valid([]byte(sb.String())) {
				lines <- sb.String()
				break
			}
		}
		_, _ = io.Copy(io.Discard, r) // drain whatever follows; nothing is expected
	}()

	var announced string
	select {
	case announced = <-lines:
	case err := <-done:
		t.Fatalf("serve returned %v before announcing", err)
	case <-time.After(15 * time.Second):
		t.Fatal("serve announced nothing within 15s")
	}
	took = time.Since(began)

	var object map[string]string
	if err := json.Unmarshal([]byte(announced), &object); err != nil || len(object) != 1 || object["url"] == "" {
		t.Fatalf("the startup line %q is not the single {\"url\": ...} object (%v)", announced, err)
	}
	port, err = strconv.Atoi(object["url"][strings.LastIndexByte(object["url"], ':')+1:])
	if err != nil {
		t.Fatalf("the startup URL %q carries no port", object["url"])
	}

	stop = func() error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatalf("sending SIGTERM: %v", err)
		}
		select {
		case err := <-done:
			_ = w.Close() // the pipe's writer; the reader goroutine then ends
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not return within 10s of SIGTERM")
			return nil
		}
	}
	return port, took, stop
}

// statusOverTheWire sends GET / to the loopback listener on port naming host.
func statusOverTheWire(t *testing.T, port int, host string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(port)+"/", nil)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Host = host
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET / naming %q: %v", host, err)
	}
	defer resp.Body.Close() //nolint:errcheck // test cleanup
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

// TestServe_GatheringNeverStallsOrStopsTheStartup is SPEC/WEB.md Acceptance
// Criterion 301 through serve itself, started with --allow-host
// intranet.example: with lookups that never answer the
// startup line is printed no more than the lookup timeout after the start, and
// the server serves localhost and the hostname; with lookups that fail and a
// hostname read that failed, it starts, serves the loopback names, writes no
// record, and exits 0 on SIGTERM.
func TestServe_GatheringNeverStallsOrStopsTheStartup(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")
	savedSources, savedHostname := machineNameSources, serverHostname
	t.Cleanup(func() { machineNameSources, serverHostname = savedSources, savedHostname })

	t.Run("never-answering lookups", func(t *testing.T) {
		resolvers := make(chan *fakeResolver, 1)
		block := make(chan struct{})
		t.Cleanup(func() { close(block) })
		machineNameSources = func(string) nameSources {
			src, r, _, _ := fakeSources("devbox")
			r.setBlock(block)
			resolvers <- r
			return src
		}
		port, took, stop := serveUntilAnnounced(t, options{host: "127.0.0.1", port: 0, portExplicit: true, noOpen: true, allowHosts: intranetOnly})
		if took > lookupTimeout+time.Second {
			t.Errorf("the startup line came %v after the start, want the gathering bounded by %v", took, lookupTimeout)
		}
		resolver := <-resolvers
		if cname, addr, _ := resolver.calls(); cname != 1 || addr != 2 {
			t.Errorf("lookups started: cname %d, addr %d; want 1 and 2", cname, addr)
		}
		for _, host := range []string{"localhost", "devbox"} {
			if got := statusOverTheWire(t, port, net.JoinHostPort(host, strconv.Itoa(port))); got != http.StatusOK {
				t.Errorf("GET / naming %s = %d, want 200", host, got)
			}
		}
		if err := stop(); err != nil {
			t.Errorf("serve = %v after SIGTERM, want nil (exit 0)", err)
		}
	})

	t.Run("failing lookups and hostname read", func(t *testing.T) {
		machineNameSources = func(string) nameSources {
			src, _, _, _ := fakeSources(readHostname(func() (string, error) { return "", errNoAnswer }))
			return src
		}
		buf := captureLog(t)
		port, _, stop := serveUntilAnnounced(t, options{host: "127.0.0.1", port: 0, portExplicit: true, noOpen: true, allowHosts: intranetOnly})
		for _, host := range []string{"127.0.0.1", "localhost", "[::1]"} {
			if got := statusOverTheWire(t, port, host+":"+strconv.Itoa(port)); got != http.StatusOK {
				t.Errorf("GET / naming %s = %d, want 200", host, got)
			}
		}
		if err := stop(); err != nil {
			t.Errorf("serve = %v after SIGTERM, want nil (exit 0)", err)
		}
		if lines := logLines(buf); len(lines) != 0 {
			t.Errorf("failing lookups wrote %d record(s), want none:\n%s", len(lines), buf.String())
		}
	})
}
