package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FlavioCFOliveira/Groadmap/internal/utils"
)

// errNoAnswer is the failure the fake resolver reports for a name it holds no
// answer for.
var errNoAnswer = errors.New("no answer")

// fakeResolver stands in for the system resolver (SPEC/WEB.md Acceptance
// Criteria 298, 301, 302). It answers canonical-name and reverse lookups from
// its maps and counts every call. It also has a forward lookup that resolves
// names the way a DNS-rebinding attacker would, so a test can prove the host
// check never calls it.
type fakeResolver struct {
	cname   map[string]string
	addr    map[string][]string
	forward map[string][]string
	// block, when set, makes every lookup wait for it to be closed, ignoring
	// the context, as a resolver that never answers does.
	block chan struct{}
	// entered is signalled once per lookup that started waiting on block.
	entered    chan struct{}
	mu         sync.Mutex
	cnameCalls int
	addrCalls  int
	hostCalls  int
}

func newFakeResolver() *fakeResolver {
	return &fakeResolver{cname: map[string]string{}, addr: map[string][]string{}, forward: map[string][]string{}}
}

func (f *fakeResolver) wait() {
	f.mu.Lock()
	block, entered := f.block, f.entered
	f.mu.Unlock()
	if block == nil {
		return
	}
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	<-block
}

func (f *fakeResolver) LookupCNAME(_ context.Context, host string) (string, error) {
	f.mu.Lock()
	f.cnameCalls++
	f.mu.Unlock()
	f.wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if name, ok := f.cname[host]; ok {
		return name, nil
	}
	return "", errNoAnswer
}

func (f *fakeResolver) LookupAddr(_ context.Context, addr string) ([]string, error) {
	f.mu.Lock()
	f.addrCalls++
	f.mu.Unlock()
	f.wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if names, ok := f.addr[addr]; ok {
		return append([]string(nil), names...), nil
	}
	return nil, errNoAnswer
}

// LookupHost is the forward lookup. The host check must never reach it: the
// nameResolver interface the production code holds does not even carry it.
func (f *fakeResolver) LookupHost(_ context.Context, host string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hostCalls++
	return f.forward[host], nil
}

func (f *fakeResolver) setAddr(addr string, names ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if names == nil {
		delete(f.addr, addr)
		return
	}
	f.addr[addr] = names
}

func (f *fakeResolver) setBlock(block chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.block = block
	f.entered = make(chan struct{}, 1)
}

func (f *fakeResolver) calls() (cname, addr, host int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cnameCalls, f.addrCalls, f.hostCalls
}

// fakeClock is an injected clock that moves only when the test moves it.
type fakeClock struct {
	now time.Time
	mu  sync.Mutex
}

func (c *fakeClock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fakeInterfaces is an injected interface list that counts its enumerations:
// every gathering enumerates the interfaces exactly once, so the count is the
// number of gatherings started.
type fakeInterfaces struct {
	list  []netInterface
	mu    sync.Mutex
	count int
}

func (f *fakeInterfaces) enumerate() ([]netInterface, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count++
	return f.list, nil
}

func (f *fakeInterfaces) gatherings() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.count
}

// The addresses the fake interface list assigns.
const (
	tailnetAddr = "100.101.102.103"
	downAddr    = "10.9.9.9"
	loopAddr    = "127.0.0.1"
)

// fakeSources wires a fake resolver, interface list, and clock into the
// sources a gathering reads: an up loopback interface, an up interface with a
// Tailscale address, and an interface that is down.
func fakeSources(hostname string) (nameSources, *fakeResolver, *fakeInterfaces, *fakeClock) {
	resolver := newFakeResolver()
	ifaces := &fakeInterfaces{list: []netInterface{
		{up: true, addrs: []net.IP{net.ParseIP(loopAddr)}},
		{up: true, addrs: []net.IP{net.ParseIP(tailnetAddr)}},
		{up: false, addrs: []net.IP{net.ParseIP(downAddr)}},
	}}
	clock := &fakeClock{now: time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)}
	src := nameSources{
		resolver:   resolver,
		interfaces: ifaces.enumerate,
		now:        clock.read,
		hostname:   hostname,
		timeout:    lookupTimeout,
	}
	return src, resolver, ifaces, clock
}

// intranetOnly is the list of --allow-host intranet.example, the flag criteria
// 297, 298, 301, and 302 start the server with.
var intranetOnly = []string{"intranet.example"}

// threeBinds are the three bind classes criteria 297 to 299 drive.
var threeBinds = []string{"127.0.0.1", "0.0.0.0", "192.0.2.10"}

// waitForGatheringsToSettle waits until no gathering is in progress.
func waitForGatheringsToSettle(t *testing.T, m *machineNames) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		busy := m.gathering
		m.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("a gathering of the machine names did not complete within 5s")
}

// expectStatus drives GET / with host through h and asserts the status.
func expectStatus(t *testing.T, h http.Handler, what, host string, want int) {
	t.Helper()
	rec := serveWithHost(h, http.MethodGet, "/", host, nil)
	if rec.Code != want {
		t.Errorf("%s: GET / with host %q = %d, want %d", what, host, rec.Code, want)
	}
}

// TestMachineNames_HostnameIsServedOnEveryBindClass is SPEC/WEB.md Acceptance
// Criterion 297: with --allow-host, the machine's hostname and the names
// derived from it are served on every bind class. The hostname is injected, so a dotted and a dotless hostname
// are both driven on any machine; the hostname os.Hostname reports here is
// driven as well, through the same read the document titles use.
func TestMachineNames_HostnameIsServedOnEveryBindClass(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")

	type hostnameCase struct {
		hostname string
		served   []string
		refused  []string
	}
	cases := []hostnameCase{
		{
			hostname: "devbox.corp.example",
			served:   []string{"devbox.corp.example", "DEVBOX.CORP.EXAMPLE", "devbox", "devbox.local"},
			refused:  []string{"devbox.corp.example.", "corp.example", "devbox.corp.example.local"},
		},
		{
			hostname: "devbox",
			served:   []string{"devbox", "DEVBOX", "devbox.local"},
			refused:  []string{"devbox.", "devbox.local."},
		},
	}
	if real := readHostname(os.Hostname); real != "" && isNamePart(real) {
		cases = append(cases, hostnameCase{
			hostname: real,
			served:   []string{real, strings.ToUpper(real)},
			refused:  []string{real + "."},
		})
	}

	for _, c := range cases {
		src, _, _, _ := fakeSources(c.hostname)
		machine := gatherMachineNames(src)
		for _, bind := range threeBinds {
			h := newHandler(newHostPolicy(bind, guardPort).withNames(machine, intranetOnly))
			what := "hostname " + c.hostname + ", bind " + bind
			for _, name := range c.served {
				expectStatus(t, h, what, hostPort(name, guardPort), http.StatusOK)
			}
			for _, name := range c.refused {
				expectStatus(t, h, what, hostPort(name, guardPort), http.StatusForbidden)
			}
		}
	}
}

// TestMachineNames_ResolverNamesAreServedAndForwardResolutionAdmitsNothing is
// SPEC/WEB.md Acceptance Criterion 298, with --allow-host intranet.example.
//
// The system resolver is replaced, for the duration of the test, by one that
// counts every DNS exchange it would make, so a host check that resolved a
// request name through the standard library would be seen as well as one that
// called the injected forward lookup.
func TestMachineNames_ResolverNamesAreServedAndForwardResolutionAdmitsNothing(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")

	var dialsMu sync.Mutex
	dials := 0
	saved := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		dialsMu.Lock()
		dials++
		dialsMu.Unlock()
		return nil, errNoAnswer
	}}
	t.Cleanup(func() { net.DefaultResolver = saved })

	src, resolver, ifaces, _ := fakeSources("box")
	resolver.cname["box"] = "box.corp.example."
	resolver.setAddr(tailnetAddr, "box.tailnet-x.ts.net.")
	resolver.setAddr(downAddr, "down-box.example.")
	resolver.forward["attacker.example"] = []string{"127.0.0.1"}
	machine := gatherMachineNames(src)
	cnameAfterStartup, addrAfterStartup, _ := resolver.calls()

	for _, bind := range threeBinds {
		h := newHandler(newHostPolicy(bind, guardPort).withNames(machine, intranetOnly))
		what := "bind " + bind
		expectStatus(t, h, what, hostPort("box.corp.example", guardPort), http.StatusOK)
		expectStatus(t, h, what, hostPort("box.tailnet-x.ts.net", guardPort), http.StatusOK)
		expectStatus(t, h, what, hostPort("box.tailnet-x.ts.net.", guardPort), http.StatusForbidden)
		expectStatus(t, h, what+" (interface down)", hostPort("down-box.example", guardPort), http.StatusForbidden)
		expectStatus(t, h, what+" (forward-resolves to 127.0.0.1)", hostPort("attacker.example", guardPort), http.StatusForbidden)
	}

	cname, addr, host := resolver.calls()
	if host != 0 {
		t.Errorf("the host check called the forward lookup %d time(s), want 0", host)
	}
	if cname != cnameAfterStartup || addr != addrAfterStartup || ifaces.gatherings() != 1 {
		t.Errorf("requests made lookups: cname %d->%d, addr %d->%d, gatherings %d; want none after startup "+
			"(the clock did not move, so no refresh is due)", cnameAfterStartup, cname, addrAfterStartup, addr, ifaces.gatherings())
	}
	dialsMu.Lock()
	defer dialsMu.Unlock()
	if dials != 0 {
		t.Errorf("the system resolver made %d DNS exchange(s) while requests were checked, want 0", dials)
	}
}

// TestAllowHost_AdmitsExactlyTheNamesItIsGiven is SPEC/WEB.md Acceptance
// Criterion 299 in process, over the real handler chain. The refused writing
// statement is proved to have run before any handler as criterion 258's test
// proves it: the graph is unchanged, the log holds only the refusals, and the
// control write with an allowed name lands.
func TestAllowHost_AdmitsExactlyTheNamesItIsGiven(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	name := servedRoadmap(t, "identity-service", graphSeedQueries()...)

	opts, _, err := parseArgs([]string{"--allow-host", "intranet.example,Wiki.Example"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	spaced, _, err := parseArgs([]string{"--allow-host", " intranet.example , Wiki.Example,intranet.example"})
	if err != nil {
		t.Fatalf("parseArgs with whitespace and a duplicate: %v", err)
	}
	if strings.Join(spaced.allowHosts, ",") != strings.Join(opts.allowHosts, ",") {
		t.Errorf("the spaced, duplicated list admits %q, want the same names as %q", spaced.allowHosts, opts.allowHosts)
	}

	src, _, _, _ := fakeSources("")
	machine := gatherMachineNames(src)
	for _, list := range [][]string{opts.allowHosts, spaced.allowHosts} {
		for _, bind := range threeBinds {
			h := newHandler(newHostPolicy(bind, guardPort).withNames(machine, list))
			what := "bind " + bind
			for _, host := range []string{"intranet.example", "INTRANET.EXAMPLE", "wiki.example"} {
				expectStatus(t, h, what, hostPort(host, guardPort), http.StatusOK)
			}
			for _, host := range []string{"other.example", "sub.intranet.example", "intranet.example."} {
				expectStatus(t, h, what, hostPort(host, guardPort), http.StatusForbidden)
			}
		}
	}

	h := newHandler(newHostPolicy("127.0.0.1", guardPort).withNames(machine, opts.allowHosts))
	write := "/roadmaps/" + name + "/graph/data?q=" + url.QueryEscape("CREATE (:Intrusion {via:'allow-host'})")
	buf := captureLog(t)
	for _, target := range []string{"/", write} {
		rec := serveWithHost(h, http.MethodGet, target, hostPort("attacker.example", guardPort), nil)
		if rec.Code != http.StatusForbidden || rec.Body.String() != refusedHostLine+"\n" {
			t.Errorf("GET %s with host attacker.example = %d %q, want 403", target, rec.Code, rec.Body.String())
		}
	}
	if lines := logLines(buf); len(lines) != 2 || levelCount(lines, "WARN") != 2 {
		t.Errorf("want exactly 2 WARN records and nothing else; got:\n%s", buf.String())
	}
	if n := countThroughTheServer(t, name, "MATCH (n:Intrusion) RETURN count(n)"); n != 0 {
		t.Fatalf("a refused request wrote %d node(s)", n)
	}
	if rec := serveWithHost(h, http.MethodGet, write, hostPort("intranet.example", guardPort), nil); rec.Code != http.StatusOK {
		t.Fatalf("the control write with an --allow-host name = %d, want 200; body=%q", rec.Code, rec.Body.String())
	}
	if n := countThroughTheServer(t, name, "MATCH (n:Intrusion) RETURN count(n)"); n != 1 {
		t.Fatalf("the control write landed %d node(s), want 1", n)
	}
}

// TestParseArgs_AllowHostElements is SPEC/WEB.md Acceptance Criterion 300 at
// the parser: every invalid element refuses the invocation with the line
// SPEC/COMMANDS.md § Web Interface publishes, naming the first invalid element
// with its surrounding whitespace removed, before serve is reached; a second
// occurrence is refused for the repetition, whatever it carries; and the
// boundary values are accepted. The exit code, the empty stdout, and the
// unbound listener are asserted end to end in tests/test_35_web_interface.py.
func TestParseArgs_AllowHostElements(t *testing.T) {
	label63 := strings.Repeat("a", 63)
	len253 := label63 + "." + label63 + "." + label63 + "." + strings.Repeat("b", 61)
	if len(len253) != 253 {
		t.Fatalf("fixture length %d, want 253", len(len253))
	}
	label64 := strings.Repeat("a", 64) + ".example"
	len254 := len253 + "b"

	refused := []struct {
		value, named string
	}{
		{"bad_name", "bad_name"},
		{"host:8080", "host:8080"},
		{"127.0.0.1", "127.0.0.1"},
		{"[::1]", "[::1]"},
		{"", ""},
		{"intranet.example.", "intranet.example."},
		{"intranet-.example", "intranet-.example"},
		{"intranet..example", "intranet..example"},
		{"intranet.example,", ""},
		{"intranet.example,,wiki.example", ""},
		{",intranet.example", ""},
		{label64, label64},
		{len254, len254},
		{"bad_name,host:8080", "bad_name"},
		{"intranet.example,  bad_name  ", "bad_name"},
		{"-intranet.example", "-intranet.example"},
		{"intranet.0x1F", "intranet.0x1F"},
		{"0X", "0X"},
		{"intra net.example", "intra net.example"},
	}
	for _, tc := range refused {
		_, help, err := parseArgs([]string{"--allow-host", tc.value, "--no-open"})
		want := `invalid input: invalid value for --allow-host: "` + tc.named + `" is not a host name`
		if help || err == nil || err.Error() != want || !errors.Is(err, utils.ErrInvalidInput) {
			t.Errorf("--allow-host %q: help %v, err %v; want %q (exit 2)", tc.value, help, err, want)
		}
		if err := Run([]string{"--allow-host=" + tc.value}, nil); err == nil || err.Error() != want {
			t.Errorf("Run --allow-host=%q = %v, want %q before any listener is bound", tc.value, err, want)
		}
	}

	for _, args := range [][]string{
		{"--allow-host", "intranet.example", "--allow-host", "wiki.example"},
		{"--allow-host", "intranet.example", "--allow-host=bad_name"},
		{"--allow-host=intranet.example", "--port", "9000", "--allow-host", ""},
	} {
		_, help, err := parseArgs(args)
		want := "invalid input: repeated flag: --allow-host"
		if help || err == nil || err.Error() != want {
			t.Errorf("parseArgs(%q): help %v, err %v; want %q", args, help, err, want)
		}
	}

	for _, tc := range []struct {
		value string
		want  []string
	}{
		{label63 + ".example", []string{label63 + ".example"}},
		{len253, []string{len253}},
		{"Intranet.Example", []string{"intranet.example"}},
		{"intranet.example, Wiki.Example ,INTRANET.example", []string{"intranet.example", "wiki.example"}},
		{"build-01.corp7.example", []string{"build-01.corp7.example"}},
	} {
		opts, help, err := parseArgs([]string{"--allow-host", tc.value})
		if help || err != nil || strings.Join(opts.allowHosts, ",") != strings.Join(tc.want, ",") {
			t.Errorf("--allow-host %q: %v, help %v, err %v; want %q", tc.value, opts.allowHosts, help, err, tc.want)
		}
	}

	// The value of a separately written --allow-host is its value, even when it
	// is the word help, and a help token after the flag is still served.
	if opts, help, err := parseArgs([]string{"--allow-host", "help"}); help || err != nil || len(opts.allowHosts) != 1 {
		t.Errorf("--allow-host help: %+v, help %v, err %v; want the name help admitted", opts, help, err)
	}
	if _, help, err := parseArgs([]string{"--allow-host", "a.example", "--allow-host", "b.example", "--help"}); !help || err != nil {
		t.Errorf("a help token after a repeated --allow-host: help %v, err %v; want the help", help, err)
	}
}

// TestMachineNames_GatheringNeverStallsOrStopsTheServer is SPEC/WEB.md
// Acceptance Criterion 301 at the gathering: lookups that never answer end the
// gathering at the lookup timeout, and lookups that fail, with a hostname read
// that failed, leave the loopback names served and write no record. The whole
// startup, through serve, is driven by the unix-only test beside this one.
func TestMachineNames_GatheringNeverStallsOrStopsTheServer(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")

	src, resolver, _, _ := fakeSources("devbox")
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	resolver.setBlock(block)

	began := time.Now()
	machine := gatherMachineNames(src)
	elapsed := time.Since(began)
	if elapsed > lookupTimeout+250*time.Millisecond {
		t.Errorf("the gathering with lookups that never answer took %v, want at most %v", elapsed, lookupTimeout)
	}
	if cname, addr, _ := resolver.calls(); cname != 1 || addr != 2 {
		t.Fatalf("lookups started: cname %d, addr %d; want 1 and 2 (the bound above would prove nothing)", cname, addr)
	}
	h := newHandler(newHostPolicy("127.0.0.1", guardPort).withNames(machine, intranetOnly))
	expectStatus(t, h, "never-answering lookups", hostPort("localhost", guardPort), http.StatusOK)
	expectStatus(t, h, "never-answering lookups", hostPort("devbox", guardPort), http.StatusOK)

	buf := captureLog(t)
	failing, _, _, _ := fakeSources(readHostname(func() (string, error) { return "", errNoAnswer }))
	machine = gatherMachineNames(failing)
	h = newHandler(newHostPolicy("127.0.0.1", guardPort).withNames(machine, intranetOnly))
	for _, host := range []string{"127.0.0.1", "localhost", "[::1]"} {
		expectStatus(t, h, "failing lookups", hostPort(host, guardPort), http.StatusOK)
	}
	if lines := logLines(buf); len(lines) != 0 {
		t.Errorf("failing lookups wrote %d record(s), want none:\n%s", len(lines), buf.String())
	}
}

// TestMachineNames_ARefusedNameStartsOneRateLimitedRefresh is SPEC/WEB.md
// Acceptance Criterion 302, driven through injected lookups and an injected
// clock. The fake interface list counts every gathering.
func TestMachineNames_ARefusedNameStartsOneRateLimitedRefresh(t *testing.T) {
	t.Setenv("HOME", shortHome(t))
	seedRoadmap(t, "identity-service")

	src, resolver, ifaces, clock := fakeSources("devbox")
	src.timeout = time.Minute // a blocked lookup is released by the test, not by the timeout
	machine := gatherMachineNames(src)
	h := newHandler(newHostPolicy("127.0.0.1", guardPort).withNames(machine, intranetOnly))
	vpn := hostPort("vpn-box.tailnet-x.ts.net", guardPort)
	expectGatherings := func(what string, want int) {
		t.Helper()
		waitForGatheringsToSettle(t, machine)
		if got := ifaces.gatherings(); got != want {
			t.Errorf("%s: %d gathering(s) started in all, want %d", what, got, want)
		}
	}

	// The name appears after startup. Inside the first 30 seconds a refusal
	// starts nothing.
	resolver.setAddr(tailnetAddr, "vpn-box.tailnet-x.ts.net.")
	clock.advance(29 * time.Second)
	expectStatus(t, h, "29s after startup", vpn, http.StatusForbidden)
	expectGatherings("a refusal 29s after startup", 1)

	// At 30 seconds the refusal starts exactly one gathering, and once it has
	// completed the same request is served.
	clock.advance(time.Second)
	expectStatus(t, h, "30s after startup", vpn, http.StatusForbidden)
	expectGatherings("a refusal 30s after startup", 2)
	expectStatus(t, h, "after the refresh", vpn, http.StatusOK)

	// Less than 30 seconds after that gathering began, a refusal starts none.
	clock.advance(10 * time.Second)
	expectStatus(t, h, "10s after the refresh", hostPort("ghost.example", guardPort), http.StatusForbidden)
	expectGatherings("a refusal 10s after the previous gathering", 2)

	// Refusals that are not for an unknown name start none, even when one is
	// due: an allowed name on another port, an IP literal, no host, and a
	// refusal by rule 14.
	clock.advance(time.Minute)
	expectStatus(t, h, "an allowed name on another port", hostPort("localhost", guardPort+1), http.StatusForbidden)
	expectStatus(t, h, "a machine name on another port", hostPort("devbox", guardPort+1), http.StatusForbidden)
	expectStatus(t, h, "an IP literal", hostPort("127.0.0.2", guardPort), http.StatusForbidden)
	expectStatus(t, h, "no host", "", http.StatusForbidden)
	if rec := serveWithHost(h, http.MethodGet, "/", hostPort("localhost", guardPort),
		http.Header{"Sec-Fetch-Site": {"cross-site"}}); rec.Code != http.StatusForbidden {
		t.Errorf("a cross-site request = %d, want 403", rec.Code)
	}
	expectGatherings("refusals that name no unknown name", 2)

	// With the reverse lookup blocked, the request that starts a gathering and
	// every request after it are answered before the lookup is released, and
	// many concurrent refusals start one gathering between them.
	block := make(chan struct{})
	released := false
	t.Cleanup(func() {
		if !released {
			close(block)
		}
	})
	resolver.setBlock(block)
	resolver.setAddr(tailnetAddr) // the answer is withdrawn
	expectStatus(t, h, "the request that starts a blocked gathering", hostPort("ghost.example", guardPort), http.StatusForbidden)
	select {
	case <-resolver.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the refresh never reached the blocked lookup")
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := serveWithHost(h, http.MethodGet, "/", hostPort("ghost.example", guardPort), nil); rec.Code != http.StatusForbidden {
				t.Errorf("a concurrent refusal = %d, want 403", rec.Code)
			}
		}()
	}
	wg.Wait()
	clock.advance(time.Minute) // a refresh would be due, but one is in progress
	expectStatus(t, h, "a refusal during the gathering", hostPort("ghost.example", guardPort), http.StatusForbidden)
	expectStatus(t, h, "the previous set during the gathering", vpn, http.StatusOK)
	expectStatus(t, h, "localhost during the gathering", hostPort("localhost", guardPort), http.StatusOK)
	if got := ifaces.gatherings(); got != 3 {
		t.Errorf("gatherings while one is blocked = %d, want 3", got)
	}
	released = true
	close(block)

	// The withdrawn answer leaves the set once that refresh completes.
	expectGatherings("after the blocked gathering", 3)
	expectStatus(t, h, "after the answer was withdrawn", vpn, http.StatusForbidden)
}

// TestRunServer_ShutdownDoesNotWaitForARefresh is the last sentence of
// SPEC/WEB.md Acceptance Criterion 302: a graceful shutdown with a gathering in
// progress returns nil (exit 0) without waiting for it.
func TestRunServer_ShutdownDoesNotWaitForARefresh(t *testing.T) {
	src, resolver, ifaces, clock := fakeSources("devbox")
	src.timeout = time.Hour
	machine := gatherMachineNames(src)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	resolver.setBlock(block)
	clock.advance(refreshInterval)
	machine.requestRefresh()
	select {
	case <-resolver.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the refresh never reached the blocked lookup")
	}
	if ifaces.gatherings() != 2 {
		t.Fatalf("gatherings = %d, want 2", ifaces.gatherings())
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	sigCh := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() {
		done <- runServer(ln, sigCh, newHostPolicy("127.0.0.1", port).withNames(machine, intranetOnly))
	}()
	sigCh <- os.Interrupt
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("runServer = %v, want nil (exit 0)", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the graceful shutdown waited for the gathering in progress")
	}
	if machine.ctx.Err() == nil {
		t.Error("the shutdown did not abandon the gathering in progress")
	}
}
