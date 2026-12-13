package main

/*
#include <stdlib.h>
*/
import "C"

import "unsafe"

// The C surface, small and total. Each call returns 0 when done or -1 when refused
// (set_interfaces: or applied without the entries it could not read), and status's
// "error" then says why; status returns malloc'd JSON, freed with
// plebian_tailnet_free.

//export plebian_tailnet_start
func plebian_tailnet_start(dir, hostname, control, sockets, target *C.char) C.int {
	return rc(start(Config{Dir: C.GoString(dir), Hostname: C.GoString(hostname), Control: C.GoString(control),
		Sockets: C.GoString(sockets), Target: C.GoString(target)}))
}

//export plebian_tailnet_status
func plebian_tailnet_status() *C.char {
	return C.CString(string(statusJSON()))
}

//export plebian_tailnet_set_target
func plebian_tailnet_set_target(target *C.char) C.int {
	return rc(setTarget(C.GoString(target)))
}

//export plebian_tailnet_set_interfaces
func plebian_tailnet_set_interfaces(network *C.char) C.int {
	return rc(setInterfaces([]byte(C.GoString(network))))
}

//export plebian_tailnet_poke
func plebian_tailnet_poke() C.int {
	return rc(poke())
}

//export plebian_tailnet_stop
func plebian_tailnet_stop() C.int {
	stop()
	return 0
}

// plebian_tailnet_wait blocks until anything status reports may have changed since
// version seen, and returns the new version: a status stream with no timer. Call it
// off the UI thread.
//
//export plebian_tailnet_wait
func plebian_tailnet_wait(seen C.longlong) C.longlong {
	return C.longlong(wait(int64(seen)))
}

//export plebian_tailnet_free
func plebian_tailnet_free(p *C.char) {
	C.free(unsafe.Pointer(p))
}

func rc(err error) C.int {
	if record(err) != nil {
		return -1
	}
	return 0
}
