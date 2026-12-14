//go:build !android

package main

// Elsewhere the monitor reads the default route from the OS itself.
func setDefaultRoute(ifName, gateway string) {}
