//go:build android

package main

import "tailscale.com/net/netmon"

// On Android the monitor's default route is only what the app tells it
// (net/netmon/interfaces_android.go defaultRoute; it never reads a routing table), and
// its gateway guess falls back to /proc/net/route, which apps cannot read.
func setDefaultRoute(ifName, gateway string) {
	netmon.UpdateLastKnownDefaultRouteInterface(ifName)
	netmon.UpdateLastKnownDefaultGateway(gateway)
}
