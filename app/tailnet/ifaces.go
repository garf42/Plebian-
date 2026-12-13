// Interfaces as the phone reports them. Android denies an app netlink (RTM_GETLINK from
// Android 11) and /proc/net, so Go's net.Interfaces fails there and tsnet's network
// monitor would see nothing (net/netmon/state.go netInterfaces, v1.106.1). The
// Tailscale Android app answers with netmon.RegisterInterfaceGetter fed from Java's
// NetworkInterface; this node does the same, fed through setInterfaces by the Kotlin
// side (java.net.NetworkInterface plus the default network's LinkProperties).
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"

	"tailscale.com/net/netmon"
)

// Iface is one interface as setInterfaces takes it.
type Iface struct {
	Name      string   `json:"name"`
	Index     int      `json:"index"`
	MTU       int      `json:"mtu"`
	Up        bool     `json:"up"`
	Loopback  bool     `json:"loopback"`
	P2P       bool     `json:"p2p"`
	Multicast bool     `json:"multicast"`
	Addrs     []string `json:"addrs"` // CIDR, e.g. 192.168.1.5/24
}

// Network is setInterfaces' whole argument: the interfaces, the default network's
// interface name and its gateway (Android's LinkProperties; empty when unknown).
type Network struct {
	Interfaces []Iface `json:"interfaces"`
	Default    string  `json:"default"`
	Gateway    string  `json:"gateway"`
}

var (
	ifMu  sync.Mutex
	fed   []netmon.Interface
	isFed bool
)

func init() {
	netmon.RegisterInterfaceGetter(interfaces)
}

// interfaces is the monitor's getter: the fed list once one was given; before that
// the OS's own list (linux hosts), or none where the OS refuses (Android before the
// first feed: the node then sees no network until the feed and a poke).
func interfaces() ([]netmon.Interface, error) {
	ifMu.Lock()
	if isFed {
		out := append([]netmon.Interface(nil), fed...)
		ifMu.Unlock()
		return out, nil
	}
	ifMu.Unlock()
	ifs, err := net.Interfaces()
	if err != nil {
		return []netmon.Interface{}, nil
	}
	out := make([]netmon.Interface, len(ifs))
	for i := range ifs {
		out[i].Interface = &ifs[i]
	}
	return out, nil
}

// setInterfaces takes the phone's network as the Kotlin side reads it. Only malformed
// JSON is refused; an entry it cannot read (an interface with no name, an address that
// is not a prefix, a gateway that is not an address) is left out and named in the
// error, and the rest is applied: vendors' NetworkInterface output varies, and one odd
// entry must not leave the node with no network.
func setInterfaces(js []byte) error {
	var nw Network
	if err := json.Unmarshal(js, &nw); err != nil {
		return err
	}
	var skipped []error
	list := make([]netmon.Interface, 0, len(nw.Interfaces))
	for _, f := range nw.Interfaces {
		if f.Name == "" {
			skipped = append(skipped, fmt.Errorf("interface %d has no name", f.Index))
			continue
		}
		var fl net.Flags
		for _, b := range []struct {
			on bool
			f  net.Flags
		}{{f.Up, net.FlagUp | net.FlagRunning}, {f.Loopback, net.FlagLoopback}, {f.P2P, net.FlagPointToPoint}, {f.Multicast, net.FlagMulticast}} {
			if b.on {
				fl |= b.f
			}
		}
		// Non-nil even when empty, so Addrs never falls back to netlink (netmon
		// Interface.Addrs).
		addrs := []net.Addr{}
		for _, a := range f.Addrs {
			p, err := netip.ParsePrefix(a)
			if err != nil {
				skipped = append(skipped, fmt.Errorf("%s: %w", f.Name, err))
				continue
			}
			addrs = append(addrs, &net.IPNet{IP: p.Addr().AsSlice(), Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen())})
		}
		list = append(list, netmon.Interface{
			Interface: &net.Interface{Index: f.Index, MTU: f.MTU, Name: f.Name, Flags: fl},
			AltAddrs:  addrs,
		})
	}
	if nw.Gateway != "" {
		if _, err := netip.ParseAddr(nw.Gateway); err != nil {
			skipped = append(skipped, fmt.Errorf("gateway: %w", err))
			nw.Gateway = ""
		}
	}
	ifMu.Lock()
	fed, isFed = list, true
	ifMu.Unlock()
	setDefaultRoute(nw.Default, nw.Gateway)
	return errors.Join(skipped...)
}
