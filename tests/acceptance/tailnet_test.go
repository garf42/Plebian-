package acceptance

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

// joinWait bounds how long the box may take to join the tailnet once signed in: the 60 s
// the harness allows the server for any reaction.
const joinWait = 60 * time.Second

// pairLink is the pairing link install prints last: the box's address and a code.
var pairLink = regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`)

// control is a tailnet of the test's own: tailscale.com's test control server and a DERP
// relay with STUN on loopback, standing in for Tailscale's (or the owner's Headscale).
func control(t testing.TB, requireAuth bool, authKey string) *testcontrol.Server {
	derp := integration.RunDERPAndSTUN(t, func(string, ...any) {}, "127.0.0.1")
	c := &testcontrol.Server{DERPMap: derp, RequireAuth: requireAuth, RequireAuthKey: authKey, AllNodesSameUser: true, Logf: func(string, ...any) {}}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	return c
}

// installLines starts install and returns its output line by line.
func installLines(t testing.TB, args ...string) (<-chan string, func() error) {
	cmd := sudo(args...)
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatalf("install: %v", err)
	}
	lines := make(chan string, 256)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	t.Cleanup(func() { cmd.Process.Kill() })
	return lines, cmd.Wait
}

// await reads lines until one matches, the output ends or the time runs out.
func await(t testing.TB, lines <-chan string, re *regexp.Regexp, d time.Duration, seen *[]string) []string {
	deadline := time.After(d)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("install ended without %q:\n%s", re, strings.Join(*seen, "\n"))
			}
			*seen = append(*seen, l)
			if m := re.FindStringSubmatch(l); m != nil {
				return m
			}
		case <-deadline:
			t.Fatalf("no %q within %v:\n%s", re, d, strings.Join(*seen, "\n"))
		}
	}
}

// phone is a device on the same tailnet, as the owner's phone is with the Tailscale app.
func phone(t testing.TB, c *testcontrol.Server) *http.Client {
	ts := &tsnet.Server{Dir: t.TempDir(), Hostname: "phone", ControlURL: c.BaseURL(), Ephemeral: true, Logf: func(string, ...any) {},
		UserLogf: func(format string, args ...any) {
			if u := regexp.MustCompile(`https?://\S+/auth/\S+`).FindString(fmt.Sprintf(format, args...)); u != "" {
				c.CompleteAuth(u)
			}
		}}
	t.Cleanup(func() { ts.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), joinWait)
	defer cancel()
	if _, err := ts.Up(ctx); err != nil {
		t.Fatalf("the phone did not join the tailnet: %v", err)
	}
	hc := ts.HTTPClient()
	hc.Timeout = joinWait
	return hc
}

// TestTailnetPath drives the auth-key half of the owner's setup (PL-07, PL-08, AG-09): with an
// auth key given as a file only root can read, install prints the box's tailnet address and a
// pairing link naming it. The sign-in link's half, and pairing and the rest over the tailnet,
// is scenario A27's box half (a27_test.go). Not a scenario.
func TestTailnetPath(t *testing.T) {
	bin := Artifact(t)

	t.Run("auth key", func(t *testing.T) {
		key := "tskey-acceptance-" + fmt.Sprint(time.Now().UnixNano())
		c := control(t, false, key)
		dir := t.TempDir() // root's, 0700: the server's account cannot read in it
		os.Chmod(dir, 0o700)
		kf := filepath.Join(dir, "authkey")
		os.WriteFile(kf, []byte(key+"\n"), 0o600)
		root := filepath.Join("/opt", fmt.Sprintf("plebian-acc-%d", time.Now().UnixNano()))
		t.Cleanup(func() { sudo(bin, "uninstall", "--root", root).Run() })
		lines, wait := installLines(t, bin, "install", "--root", root, "--control-url", c.BaseURL(), "--auth-key-file", kf, "--speech-from", "none")
		var seen []string
		on := await(t, lines, regexp.MustCompile(`^On your tailnet as (\S+)$`), 2*joinWait, &seen)
		m := await(t, lines, pairLink, joinWait, &seen)
		wait()
		if m[1] != on[1] {
			t.Errorf("the pairing link names %s; the box is on the tailnet as %s", m[1], on[1])
		}
	})
}
