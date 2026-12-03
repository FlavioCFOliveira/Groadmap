package web

import (
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// lookupTimeout bounds every name lookup of a gathering of the machine names.
// The lookups of one gathering run concurrently, so a gathering ends no more
// than this long after its lookups start, whatever the resolver does
// (SPEC/WEB.md § Security and Constraints, rule 13, "When the machine names are
// gathered").
const lookupTimeout = 2 * time.Second

// refreshInterval is the least time between the starts of two gatherings of the
// machine names, the startup gathering included (SPEC/WEB.md § Security and
// Constraints, rule 13, "A refusal for a name starts a refresh").
const refreshInterval = 30 * time.Second

// nameResolver is the part of net.Resolver a gathering uses: the canonical name
// of the hostname and the reverse-DNS names of the machine's own addresses. It
// deliberately has no forward lookup: forward resolution of a request's host
// name is never used to admit it (SPEC/WEB.md § Security and Constraints,
// rule 13, "Names are the boundary"). *net.Resolver satisfies it.
type nameResolver interface {
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// netInterface is one network interface as a gathering needs it: whether it is
// up and the addresses assigned to it.
type netInterface struct {
	addrs []net.IP
	up    bool
}

// nameSources are the sources a gathering of the machine names reads. In
// production they are the system's own (systemNameSources); a test injects its
// own so that every outcome of the resolver, the interface list, and the clock
// can be driven on any machine.
type nameSources struct {
	// resolver answers the canonical-name and reverse lookups.
	resolver nameResolver
	// interfaces enumerates the machine's network interfaces.
	interfaces func() ([]netInterface, error)
	// now reads the clock that rate-limits the refreshes.
	now func() time.Time
	// hostname is the hostname read once at startup for the document titles,
	// or the empty string when that read failed or returned nothing.
	hostname string
	// timeout bounds every lookup of a gathering.
	timeout time.Duration
}

// systemNameSources returns the production sources: the system resolver, the
// system's interface list, the wall clock, and hostname, the value read once at
// startup for the document titles.
func systemNameSources(hostname string) nameSources {
	return nameSources{
		resolver:   net.DefaultResolver,
		interfaces: systemInterfaces,
		now:        time.Now,
		hostname:   hostname,
		timeout:    lookupTimeout,
	}
}

// systemInterfaces enumerates the machine's network interfaces with their
// unicast addresses. An interface whose addresses cannot be read contributes no
// address.
func systemInterfaces() ([]netInterface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]netInterface, 0, len(ifaces))
	for i := range ifaces {
		addrs, aerr := ifaces[i].Addrs()
		if aerr != nil {
			continue
		}
		ips := make([]net.IP, 0, len(addrs))
		for _, a := range addrs {
			switch v := a.(type) {
			case *net.IPNet:
				ips = append(ips, v.IP)
			case *net.IPAddr:
				ips = append(ips, v.IP)
			}
		}
		out = append(out, netInterface{addrs: ips, up: ifaces[i].Flags&net.FlagUp != 0})
	}
	return out, nil
}

// nameSet is a set of host names, each held lower-cased under ASCII folding, so
// a lookup with a lower-cased request name compares ignoring ASCII case.
type nameSet map[string]struct{}

// machineNames is the set of names the machine is known by, as rule 13 of
// SPEC/WEB.md § Security and Constraints defines it: the hostname, its first
// label, that label followed by `.local`, the hostname's canonical name, and
// the reverse-DNS names of the addresses of every interface that is up.
//
// The set is gathered once at startup and then again in the background, at
// most once per refreshInterval, when a request is refused for a name the set
// does not hold. A refresh replaces the set as a whole, through an atomic
// pointer, so every request reads either the previous set or the new one and
// none waits for a gathering. The machineNames value owns the refresh
// goroutine; abandon cancels a gathering in progress, which the graceful
// shutdown does without waiting for it.
type machineNames struct {
	// ctx bounds every gathering for the life of the server; abandon cancels it.
	ctx    context.Context
	cancel context.CancelFunc
	// src are the sources every gathering reads.
	src nameSources
	// lastStart is when the previous gathering started. Guarded by mu.
	lastStart time.Time
	// set is the current set of machine names, replaced as a whole.
	set atomic.Pointer[nameSet]
	// fixed are the names derived from the hostname without a lookup, held in
	// every set: the hostname is read once and never again.
	fixed []string
	// mu guards lastStart and gathering.
	mu sync.Mutex
	// gathering reports a refresh in progress. Guarded by mu.
	gathering bool
}

// gatherMachineNames gathers the machine names from src once, before it
// returns, and returns the set ready for the request guard. The gathering takes
// no more than src.timeout beyond the interface enumeration; a lookup that
// fails, times out, or returns nothing contributes nothing and is not an error.
func gatherMachineNames(src nameSources) *machineNames {
	ctx, cancel := context.WithCancel(context.Background())
	m := &machineNames{ctx: ctx, cancel: cancel, src: src, fixed: hostnameNames(src.hostname)}
	m.lastStart = src.now()
	set := m.gather()
	m.set.Store(&set)
	return m
}

// hostnameNames returns the names derived from hostname without a lookup,
// lower-cased: the hostname, its first label when it contains a dot, and the
// first label followed by `.local`. An empty hostname yields none.
func hostnameNames(hostname string) []string {
	if hostname == "" {
		return nil
	}
	names := []string{lowerASCIIString(hostname)}
	label := hostname
	if i := strings.IndexByte(hostname, '.'); i >= 0 {
		label = hostname[:i]
		if label != "" {
			names = append(names, lowerASCIIString(label))
		}
	}
	if label != "" {
		names = append(names, lowerASCIIString(label)+".local")
	}
	return names
}

// holds reports whether name, a request host part that is a name, is one of
// the machine names, compared ignoring ASCII case. A nil receiver holds none.
func (m *machineNames) holds(name string) bool {
	if m == nil {
		return false
	}
	set := m.set.Load()
	if set == nil {
		return false
	}
	_, ok := (*set)[lowerASCIIString(name)]
	return ok
}

// requestRefresh starts a gathering in the background, unless one is in
// progress, less than refreshInterval has passed since the previous one
// started, or the set has been abandoned. It never waits for the gathering. A
// nil receiver does nothing.
func (m *machineNames) requestRefresh() {
	if m == nil {
		return
	}
	m.mu.Lock()
	now := m.src.now()
	if m.gathering || m.ctx.Err() != nil || now.Sub(m.lastStart) < refreshInterval {
		m.mu.Unlock()
		return
	}
	m.gathering = true
	m.lastStart = now
	m.mu.Unlock()

	go m.refresh()
}

// refresh runs one background gathering and, unless the set was abandoned
// meanwhile, replaces the set with its result as a whole.
func (m *machineNames) refresh() {
	set := m.gather()
	if m.ctx.Err() == nil {
		m.set.Store(&set)
	}
	m.mu.Lock()
	m.gathering = false
	m.mu.Unlock()
}

// abandon cancels a gathering in progress and prevents any further one. The
// graceful shutdown calls it and does not wait for the gathering to end. A nil
// receiver does nothing.
func (m *machineNames) abandon() {
	if m == nil {
		return
	}
	m.cancel()
}

// gather enumerates the interfaces and runs every lookup concurrently, each
// bounded by src.timeout, and returns the names held then: the fixed names
// plus every answer received before the timeout. It returns at the timeout
// without waiting for a lookup still unanswered, so a resolver that never
// answers cannot stall it; such a lookup's goroutine writes into a buffered
// channel and ends whenever the lookup does.
func (m *machineNames) gather() nameSet {
	set := make(nameSet, len(m.fixed)+4)
	for _, name := range m.fixed {
		set[name] = struct{}{}
	}

	ctx, cancel := context.WithTimeout(m.ctx, m.src.timeout)
	defer cancel()

	var addrs []string
	if ifaces, err := m.src.interfaces(); err == nil {
		for _, iface := range ifaces {
			if !iface.up {
				continue
			}
			for _, ip := range iface.addrs {
				if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
					continue
				}
				addrs = append(addrs, ip.String())
			}
		}
	}

	pending := len(addrs)
	if m.src.hostname != "" {
		pending++
	}
	results := make(chan []string, pending)
	resolver := m.src.resolver
	if m.src.hostname != "" {
		hostname := m.src.hostname
		go func() {
			name, err := resolver.LookupCNAME(ctx, hostname)
			if err != nil {
				results <- nil
				return
			}
			results <- []string{name}
		}()
	}
	for _, addr := range addrs {
		go func() {
			names, err := resolver.LookupAddr(ctx, addr)
			if err != nil {
				names = nil
			}
			results <- names
		}()
	}

	for ; pending > 0; pending-- {
		select {
		case names := <-results:
			for _, name := range names {
				addResolvedName(set, name)
			}
		case <-ctx.Done():
			return set
		}
	}
	return set
}

// addResolvedName adds a name a resolver reported to set, with exactly one
// trailing dot removed when it ends in one. A name that is then empty adds
// nothing.
func addResolvedName(set nameSet, name string) {
	name = strings.TrimSuffix(name, ".")
	if name == "" {
		return
	}
	set[lowerASCIIString(name)] = struct{}{}
}
