// Command testnet runs internal/testnet for the app's host-side Dart test
// (app/test/device/tailnet_test.dart): it prints one JSON line,
// {"control": <control URL>, "box": <the box's tailnet ip:port>}, then serves until its
// standard input closes. Logins are not required on this tailnet.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"testing"

	"plebian/app/tailnet/internal/testnet"
)

// tb is enough of testing.TB for the test servers outside a test binary (embedding the
// interface supplies its unexported method; only the methods below are called).
type tb struct {
	testing.TB
	cleanups []func()
}

func (*tb) Helper()                      {}
func (*tb) Logf(string, ...any)          {}
func (*tb) Fatal(args ...any)            { log.Fatal(args...) }
func (*tb) Fatalf(f string, args ...any) { log.Fatalf(f, args...) }
func (t *tb) Cleanup(f func())           { t.cleanups = append(t.cleanups, f) }
func (*tb) Name() string                 { return "testnet" }
func (*tb) Failed() bool                 { return false }
func (*tb) TempDir() string              { d, _ := os.MkdirTemp("", "testnet"); return d }

func main() {
	t := &tb{}
	dir, err := os.MkdirTemp("", "testnet-box")
	if err != nil {
		log.Fatal(err)
	}
	n := testnet.Start(t, false, dir)
	b, _ := json.Marshal(map[string]string{"control": n.Control.BaseURL(), "box": n.Box})
	fmt.Println(string(b))
	io.Copy(io.Discard, os.Stdin)
	for i := len(t.cleanups) - 1; i >= 0; i-- {
		t.cleanups[i]()
	}
	os.RemoveAll(dir)
}
