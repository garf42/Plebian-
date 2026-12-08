// Package firmware is n.firmware's oracle: Omi's button state machine (omi/button.c,
// as it is at the tag firmware/omi.pin names) compiled for the host with a fake haptic
// motor and a fake connection flag (host/), stock and with firmware/long-buzz.patch.
package firmware

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Recorded tap sequences, from Omi's own simulator suite at the tag
// (omi/firmware/omi/sim/scenarios/button/*.yaml): [press ms, gap ms, press ms, …].
var recorded = map[string][]int{
	"single-tap":                      {120},
	"double-tap":                      {100, 150, 100},
	"hold-boundary-2800ms":            {2800},
	"hold-boundary-3200ms-poweroff":   {3200},
	"long-press-powers-off":           {3500},
	"press-during-poweroff-window":    {171},
	"bounce-spam-no-ghost-poweroff":   slices.Repeat([]int{20}, 49),
	"double-tap-then-single-tap":      {100, 150, 100, 1000, 120},
	"triple-tap (a double, then one)": {100, 150, 100, 150, 100},
}

func script(connected bool, taps []int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "connected %d\nsettle\n", map[bool]int{false: 0, true: 1}[connected])
	for i, ms := range taps {
		fmt.Fprintf(&b, "%s\nwait %d\n", map[bool]string{true: "press", false: "release"}[i%2 == 0], ms)
	}
	if len(taps)%2 == 1 {
		b.WriteString("release\n")
	}
	b.WriteString("settle\n")
	return b.String()
}

var (
	includeRE = regexp.MustCompile(`(?m)^#include [<"]([^>"]+)[>"]`)
	configRE  = regexp.MustCompile(`(?m)^(CONFIG_\w+)=y\s*$`)
)

// harness compiles host/harness.c around button.c. Each header the firmware includes,
// other than its own button.h, resolves to host/stubs.h; the CONFIG_ symbols omi.conf
// enables are defined as the firmware build defines them.
func harness(t *testing.T, buttonC string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("no C compiler: ", err)
	}
	dir := t.TempDir()
	stubs, _ := filepath.Abs("host/stubs.h")
	own, _ := filepath.Abs("omi")
	var srcs []byte
	for _, f := range []string{buttonC, "omi/button.h"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		srcs = append(srcs, b...)
	}
	for _, m := range includeRE.FindAllStringSubmatch(string(srcs), -1) {
		if _, err := os.Stat(filepath.Join(own, m[1])); err == nil {
			continue
		}
		p := filepath.Join(dir, "include", m[1])
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(fmt.Sprintf("#include %q\n", stubs)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	conf, err := os.ReadFile("omi/omi.conf")
	if err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(buttonC)
	args := []string{"-Wall", "-Werror=implicit-function-declaration", "-I", filepath.Join(dir, "include"), "-I", own,
		fmt.Sprintf("-DBUTTON_C=%q", abs), "-o", filepath.Join(dir, "button"), "host/harness.c"}
	for _, m := range configRE.FindAllStringSubmatch(string(conf), -1) {
		args = append(args, "-D"+m[1]+"=1")
	}
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("compiling %s: %v\n%s", buttonC, err, out)
	}
	return filepath.Join(dir, "button")
}

// patched applies firmware/long-buzz.patch to the stock button.c.
func patched(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "button.c")
	if b, err := exec.Command("patch", "-s", "-o", out, "omi/button.c", "../../firmware/long-buzz.patch").CombinedOutput(); err != nil {
		t.Fatalf("firmware/long-buzz.patch does not apply to the tag's button.c: %v\n%s", err, b)
	}
	return out
}

// The double-tap as the phone gets it: code 2 (button.c DOUBLE_TAP) in the tag's 12 bytes,
// the two int32 words and the end checkpoint's uint32 (button.c send_tap payload[12];
// omi/firmware/docs/gatt-map.md "Button end checkpoint").
const doubleTap = "notify 2/12"

// run feeds a script to a compiled harness and returns what the firmware did. Every run
// ends with every connection reference the firmware took given back: a reference kept
// holds the pendant's one connection (host/harness.c "refs").
func run(t *testing.T, bin, in string) []string {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", bin, err)
	}
	var lines []string
	for s := bufio.NewScanner(strings.NewReader(string(out))); s.Scan(); {
		lines = append(lines, s.Text())
	}
	if len(lines) == 0 || lines[len(lines)-1] != "refs 0" {
		t.Errorf("the firmware kept connection references after %q: %q", in, lines)
		return lines
	}
	return lines[:len(lines)-1]
}

func count(lines []string, want string) int {
	n := 0
	for _, l := range lines {
		if l == want {
			n++
		}
	}
	return n
}

// D1's kill test: the long buzz (haptic.c level 3, 500 ms) answers a double-tap only
// when no phone is connected; with one, the double-tap is the stock notification.
func TestLongBuzzOnlyDisconnected(t *testing.T) {
	bin := harness(t, patched(t))
	away := run(t, bin, script(false, recorded["double-tap"]))
	if count(away, "haptic 500") != 1 {
		t.Errorf("a double-tap with no phone connected: want one 500 ms buzz, got %q", away)
	}
	if count(away, doubleTap) != 0 {
		t.Errorf("a double-tap with no phone connected reached a phone: %q", away)
	}
	near := run(t, bin, script(true, recorded["double-tap"]))
	if count(near, doubleTap) != 1 {
		t.Errorf("a double-tap with a phone connected: want one double-tap notification, got %q", near)
	}
	if count(near, "haptic 500") != 0 {
		t.Errorf("a double-tap with a phone connected buzzed long: %q", near)
	}
	// Nothing but a double-tap buzzes long.
	for name, taps := range recorded {
		if strings.Contains(name, "double") || strings.Contains(name, "triple") {
			continue
		}
		if got := run(t, bin, script(false, taps)); count(got, "haptic 500") != 0 {
			t.Errorf("%s with no phone connected buzzed long: %q", name, got)
		}
	}
	// Omi's own firmware gives no buzz for a double-tap out of range (PL-04).
	if got := run(t, harness(t, "omi/button.c"), script(false, recorded["double-tap"])); count(got, "haptic 500") != 0 {
		t.Errorf("the stock firmware buzzed long: %q", got)
	}
}

// MR-2: with no phone connected, every recorded tap sequence does on the patched firmware
// what it does on the stock one, plus one long buzz for each double-tap the stock firmware
// tells a phone of when one is connected; nothing else changes offline.
func TestOfflineTapsMatchStockButTheLongBuzz(t *testing.T) {
	stock, ours := harness(t, "omi/button.c"), harness(t, patched(t))
	buzzed := 0
	for name, taps := range recorded {
		want, got := run(t, stock, script(false, taps)), run(t, ours, script(false, taps))
		rest := slices.DeleteFunc(slices.Clone(got), func(l string) bool { return l == "haptic 500" })
		if !slices.Equal(want, rest) {
			t.Errorf("%s with no phone connected, the long buzz aside: stock %q, patched %q", name, want, got)
		}
		n, heard := len(got)-len(rest), count(run(t, stock, script(true, taps)), doubleTap)
		if n != heard {
			t.Errorf("%s with no phone connected: %d long buzzes for the %d double-taps stock tells a phone of", name, n, heard)
		}
		buzzed += n
	}
	if buzzed == 0 {
		t.Fatal("no recorded sequence buzzed long: the relation compared nothing")
	}
}

// MR-1: with the connection flag on, every recorded tap sequence gives the phone exactly
// what the stock firmware gives it, and the pendant does exactly what it does.
func TestConnectedTapsMatchStock(t *testing.T) {
	stock, ours := harness(t, "omi/button.c"), harness(t, patched(t))
	heard := 0
	for name, taps := range recorded {
		s := script(true, taps)
		want, got := run(t, stock, s), run(t, ours, s)
		if !slices.Equal(want, got) {
			t.Errorf("%s: stock %q, patched %q", name, want, got)
		}
		heard += count(got, doubleTap)
	}
	if heard == 0 {
		t.Fatal("no recorded sequence produced a double-tap: the relation compared nothing")
	}
}

// The patch changes only the double-tap branch of check_button_level: everything up to
// its `if` and from its closing brace on is the tag's, line for line.
func TestPatchTouchesOnlyDoubleTapBranch(t *testing.T) {
	p, err := os.ReadFile("../../firmware/long-buzz.patch")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(p), "\n+++ "); n != 1 || !strings.Contains(string(p), "+++ b/omi/firmware/omi/src/lib/core/button.c\n") {
		t.Fatalf("the patch must change omi/firmware/omi/src/lib/core/button.c alone (%d files)", n)
	}
	read := func(f string) []string {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(string(b), "\n")
	}
	stock, ours := read("omi/button.c"), read(patched(t))
	open := slices.IndexFunc(stock, func(l string) bool { return strings.TrimSpace(l) == "if (event == BUTTON_EVENT_DOUBLE_TAP) {" })
	if open < 0 {
		t.Fatal("the tag's button.c has no double-tap branch")
	}
	indent := stock[open][:len(stock[open])-len(strings.TrimLeft(stock[open], " "))]
	end := open + 1
	for end < len(stock) && stock[end] != indent+"}" {
		end++
	}
	if end == len(stock) {
		t.Fatal("the double-tap branch does not close")
	}
	tail := len(stock) - end
	if len(ours) < len(stock) || !slices.Equal(stock[:open+1], ours[:open+1]) || !slices.Equal(stock[end:], ours[len(ours)-tail:]) {
		t.Fatalf("the patch changes button.c outside lines %d–%d (the double-tap branch)", open+1, end+1)
	}
	if slices.Equal(stock, ours) {
		t.Fatal("the patch changes nothing")
	}
}
