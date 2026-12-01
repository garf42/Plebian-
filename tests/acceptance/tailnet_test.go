package acceptance

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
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

// control is a tailnet of the test's own: tailscale.com's test control server and a DERP
// relay with STUN on loopback, standing in for Tailscale's (or the owner's Headscale).
func control(t *testing.T, requireAuth bool, authKey string) *testcontrol.Server {
	derp := integration.RunDERPAndSTUN(t, func(string, ...any) {}, "127.0.0.1")
	c := &testcontrol.Server{DERPMap: derp, RequireAuth: requireAuth, RequireAuthKey: authKey, AllNodesSameUser: true, Logf: func(string, ...any) {}}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	return c
}

// installLines starts install and returns its output line by line.
func installLines(t *testing.T, args ...string) (<-chan string, func() error) {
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
func await(t *testing.T, lines <-chan string, re *regexp.Regexp, d time.Duration, seen *[]string) []string {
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
func phone(t *testing.T, c *testcontrol.Server) *http.Client {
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

// TestTailnetPath drives the tailnet half of the owner's setup (PL-07, PL-08, AG-09): install
// prints the sign-in link and, once it is opened, the box's tailnet address on HTTP's port 80
// with a pairing link naming it; a phone on the tailnet reaches the API there, an unpaired
// read gets nothing, and the link's code pairs it. Then the same with an auth key given as a
// file only root can read. Not a scenario.
func TestTailnetPath(t *testing.T) {
	bin := Artifact(t)
	link := regexp.MustCompile(`plebian://pair\?addr=(\S+)&code=(\S+)`)

	t.Run("sign-in link", func(t *testing.T) {
		c := control(t, true, "")
		root := filepath.Join("/opt", fmt.Sprintf("plebian-acc-%d", time.Now().UnixNano()))
		t.Cleanup(func() { sudo(bin, "uninstall", "--root", root).Run() })
		lines, wait := installLines(t, bin, "install", "--root", root, "--control-url", c.BaseURL(), "--speech-from", "none", "--browser-from", "none")
		var seen []string
		signIn := await(t, lines, regexp.MustCompile(`^Sign this box into your tailnet: (\S+)$`), 2*joinWait, &seen)
		if !c.CompleteAuth(signIn[1]) {
			t.Fatalf("the control server knows no sign-in at %s", signIn[1])
		}
		on := await(t, lines, regexp.MustCompile(`^On your tailnet as (\S+)$`), joinWait, &seen)
		m := await(t, lines, link, joinWait, &seen)
		if err := wait(); err != nil {
			t.Fatalf("install: %v\n%s", err, strings.Join(seen, "\n"))
		}
		if m[1] != on[1] || !strings.HasSuffix(m[1], ":80") || !strings.HasPrefix(m[1], "100.") {
			t.Errorf("the pairing link names %s; the box is on the tailnet as %s", m[1], on[1])
		}
		hc := phone(t, c)
		base := "http://" + m[1]
		var v struct{ Commit string }
		if resp, err := hc.Get(base + "/v1/version"); err != nil {
			t.Fatalf("the phone cannot reach the box at %s: %v", base, err)
		} else {
			json.NewDecoder(resp.Body).Decode(&v)
			resp.Body.Close()
		}
		if want := os.Getenv("PLEBIAN_COMMIT"); want != "" && v.Commit != want {
			t.Errorf("over the tailnet the server reports %q, commit under test is %q", v.Commit, want)
		}
		if resp, err := hc.Get(base + "/v1/today"); err != nil || resp.StatusCode != 401 {
			t.Errorf("an unpaired read over the tailnet: %v %v", resp, err)
		}
		k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		der, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
		body, _ := json.Marshal(map[string]string{"code": m[2], "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone"})
		resp, err := hc.Post(base+"/v1/pair", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("pairing over the tailnet: %v", err)
		}
		var p struct{ Token string }
		json.NewDecoder(resp.Body).Decode(&p)
		resp.Body.Close()
		if resp.StatusCode != 200 || p.Token == "" {
			t.Fatalf("pairing over the tailnet answered %d", resp.StatusCode)
		}
		req, _ := http.NewRequest("GET", base+"/v1/today", nil)
		req.Header.Set("Authorization", "Bearer "+p.Token)
		if resp, err := hc.Do(req); err != nil || resp.StatusCode != 200 {
			t.Errorf("Today over the tailnet, paired: %v %v", resp, err)
		}
	})

	t.Run("auth key", func(t *testing.T) {
		key := "tskey-acceptance-" + fmt.Sprint(time.Now().UnixNano())
		c := control(t, false, key)
		dir := t.TempDir() // root's, 0700: the server's account cannot read in it
		os.Chmod(dir, 0o700)
		kf := filepath.Join(dir, "authkey")
		os.WriteFile(kf, []byte(key+"\n"), 0o600)
		root := filepath.Join("/opt", fmt.Sprintf("plebian-acc-%d", time.Now().UnixNano()))
		t.Cleanup(func() { sudo(bin, "uninstall", "--root", root).Run() })
		lines, wait := installLines(t, bin, "install", "--root", root, "--control-url", c.BaseURL(), "--auth-key-file", kf, "--speech-from", "none", "--browser-from", "none")
		var seen []string
		on := await(t, lines, regexp.MustCompile(`^On your tailnet as (\S+)$`), 2*joinWait, &seen)
		m := await(t, lines, link, joinWait, &seen)
		wait()
		if m[1] != on[1] {
			t.Errorf("the pairing link names %s; the box is on the tailnet as %s", m[1], on[1])
		}
	})
}
