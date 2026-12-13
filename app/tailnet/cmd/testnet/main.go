// Command testnet runs internal/testnet for the app's host-side Dart test
// (app/test/device/tailnet_test.dart) and, with its flags, for scenario A27 on an Android
// emulator (tests/seams/tailnet.sh): it prints one JSON line,
// {"control": <the control URL as this host reaches it>, "phone_control": <as the phone
// reaches it>, "box": <the stand-in box's tailnet ip:port, or "">}, then serves until its
// standard input closes.
//
//	-auth       a node joins only once its login URL is opened (a GET of it signs it in)
//	-host H     the name the phone has for this host (10.0.2.2 on an emulator)
//	-no-box     no stand-in box: the server under test joins instead
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"testing"

	"plebian/app/tailnet/internal/testnet"
)

// tb is enough of testing.TB for the test servers outside a test binary. Embedding the
// interface supplies its unexported method; the methods below are every one that
// internal/testnet and stuntest call (testcontrol and derpserver take no TB; v1.106.1).
// Any other would be a nil call and panic, naming itself in the trace.
type tb struct {
	testing.TB
	cleanups []func()
}

func (*tb) Helper()                      {}
func (*tb) Logf(string, ...any)          {}
func (*tb) Fatal(args ...any)            { log.Fatal(args...) }
func (*tb) Fatalf(f string, args ...any) { log.Fatalf(f, args...) }
func (t *tb) Cleanup(f func())           { t.cleanups = append(t.cleanups, f) }

func main() {
	var o testnet.Options
	flag.BoolVar(&o.RequireAuth, "auth", false, "require a login, completed by a GET of its URL")
	flag.StringVar(&o.Host, "host", "", "the name the phone has for this host")
	flag.BoolVar(&o.NoBox, "no-box", false, "no stand-in box")
	flag.Parse()
	t := &tb{}
	dir, err := os.MkdirTemp("", "testnet-box")
	if err != nil {
		log.Fatal(err)
	}
	o.Dir = dir
	n := testnet.StartWith(t, o)
	b, _ := json.Marshal(map[string]string{"control": n.URL, "phone_control": n.Control.BaseURL(), "box": n.Box})
	fmt.Println(string(b))
	io.Copy(io.Discard, os.Stdin)
	for i := len(t.cleanups) - 1; i >= 0; i-- {
		t.cleanups[i]()
	}
	os.RemoveAll(dir)
}
