package feeds_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"plebian/server/feeds"
	"plebian/server/store"
	fmail "plebian/tests/fixtures/mail"
)

func mailCount(e *env) int {
	var n int
	e.s.DB.QueryRow(`SELECT COUNT(*) FROM heard WHERE source='mail'`).Scan(&n)
	return n
}

// waitMail waits up to the tests' 10 s for n mail rows and returns the count.
func waitMail(e *env, n int) int {
	deadline := time.Now().Add(10 * time.Second)
	for mailCount(e) < n && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	return mailCount(e)
}

// runMail runs the feed until the test ends; a Run that does not return then, within the
// suite's standing 10 s, is reported rather than waited on.
func runMail(t *testing.T, mf *feeds.Mail) {
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { mf.Run(rctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the mail feed's Run did not return once stopped")
		}
	})
}

// holdAfterFirst proxies IMAP to addr, holding the server's bytes from its second FETCH
// response on until held returns; it reports what held returned.
func holdAfterFirst(t *testing.T, addr string, held func() bool) (string, <-chan bool) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	res := make(chan bool, 1)
	var once sync.Once
	marker := []byte("\n* 2 FETCH")
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s, err := net.Dial("tcp", addr)
			if err != nil {
				c.Close()
				return
			}
			go func() { io.Copy(s, c); s.Close() }()
			go func() {
				defer c.Close()
				var all []byte
				sent, released := 0, false
				buf := make([]byte, 32<<10)
				for {
					n, err := s.Read(buf)
					all = append(all, buf[:n]...)
					if i := bytes.Index(all, marker); !released && i >= 0 {
						c.Write(all[sent:max(sent, i+1)])
						sent, released = max(sent, i+1), true
						once.Do(func() { res <- held() })
					}
					keep := len(all)
					for k := len(marker) - 1; !released && k >= 2; k-- { // a marker cut by the read waits for its rest
						if bytes.HasSuffix(all, marker[:k]) {
							keep -= k
							break
						}
					}
					if keep > sent {
						c.Write(all[sent:keep])
						sent = keep
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String(), res
}

// D15: the first sync lands each message as the server sends it, so it holds one message
// at a time however large the mailbox (G114): with the server's answer held after its
// first message, that message lands.
func TestMailSyncStreams(t *testing.T) {
	e := newEnv(t)
	m := fmail.New("owner@example.com", "pw")
	srv, err := m.Start("127.0.0.1:0", "127.0.0.1:0", "127.0.0.1:0", false)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for i, s := range []string{"Gravel Wednesday", "Invoice 1042", "Culvert pipe"} {
		if _, err := m.Append("INBOX", []byte(message("Dale <dale@quarry.example>", s, "Fifteen yards.")), time.Date(2026, 12, 1, 14+i, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	addr, first := holdAfterFirst(t, srv.Info["imap"].(string), func() bool { return waitMail(e, 1) >= 1 })
	mf := &feeds.Mail{L: e.l, Secrets: e.sec, Usual: hour}
	runMail(t, mf)
	if err := mf.Connect(ctx, feeds.Account{IMAP: addr, SMTP: srv.Info["smtp"].(string), User: "owner@example.com", Password: "pw"}); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-first:
		if !ok {
			t.Fatalf("the first message had not landed while the server held the rest of its answer")
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("the feed never fetched")
	}
	if n := waitMail(e, 3); n != 3 {
		t.Fatalf("%d of 3 messages landed", n)
	}
}

// D16: an account changed while the feed runs takes effect at once: the old account's
// session ends and the new one's first lands its mail without waiting half the owner's
// usual time to answer (G115). Both fixture accounts number their INBOX alike
// (UIDVALIDITY 1, UID 1), as UIDs are only an account's own (RFC 3501 2.3.1.1).
func TestMailAccountChange(t *testing.T) {
	e := newEnv(t)
	var addrs [2]string
	for i, s := range []string{"Gravel Wednesday", "Invoice 1042"} {
		m := fmail.New("owner@example.com", "pw")
		srv, err := m.Start("127.0.0.1:0", "127.0.0.1:0", "127.0.0.1:0", false)
		if err != nil {
			t.Fatal(err)
		}
		defer srv.Close()
		if _, err := m.Append("INBOX", []byte(message("Dale <dale@quarry.example>", s, "Fifteen yards.")), time.Date(2026, 12, 1, 14+i, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		addrs[i] = srv.Info["imap"].(string)
	}
	mf := &feeds.Mail{L: e.l, Secrets: e.sec, Usual: hour}
	runMail(t, mf)
	for i, addr := range addrs {
		if err := mf.Connect(ctx, feeds.Account{IMAP: addr, SMTP: addr, User: "owner@example.com", Password: "pw"}); err != nil {
			t.Fatal(err)
		}
		if n := waitMail(e, i+1); n != i+1 {
			t.Fatalf("after connecting account %d: %d mail rows; want %d", i+1, n, i+1)
		}
	}
}

// failOnce is the blob store refusing one write, the first of bytes holding marker: a
// disk full for a moment.
type failOnce struct {
	store.Blobs
	marker []byte
	once   sync.Once
	failed chan struct{} // closed at the refusal
}

func (f *failOnce) Put(ctx context.Context, b []byte) (string, error) {
	refuse := false
	if bytes.Contains(b, f.marker) {
		f.once.Do(func() { refuse = true; close(f.failed) })
	}
	if refuse {
		return "", errors.New("no space left on device")
	}
	return f.Blobs.Put(ctx, b)
}

// D21: a landing that fails mid-sync, with the server's answer still coming, ends the
// session: the client is closed from another goroutine, since go-imap's Close waits for
// its reader and the reader waits for this consumer to take the next message
// (imapclient client.go Close, fetch.go handleFetch). The feed then goes on at its own
// pace, half the owner's usual time to answer (G026): each turn of the fake clock by
// that much is a chance, taken once the failed session has ended (G163).
func TestMailLandingFailsMidSync(t *testing.T) {
	fail := &failOnce{marker: []byte("Subject: Invoice 1042"), failed: make(chan struct{})}
	e := newEnv(t, func(b store.Blobs) store.Blobs { fail.Blobs = b; return fail })
	m := fmail.New("owner@example.com", "pw")
	srv, err := m.Start("127.0.0.1:0", "127.0.0.1:0", "127.0.0.1:0", false)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for i, s := range []string{"Gravel Wednesday", "Invoice 1042", "Culvert pipe"} {
		if _, err := m.Append("INBOX", []byte(message("Dale <dale@quarry.example>", s, "Fifteen yards.")), time.Date(2026, 12, 1, 14+i, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	mf := &feeds.Mail{L: e.l, Secrets: e.sec, Usual: hour}
	runMail(t, mf)
	if err := mf.Connect(ctx, feeds.Account{IMAP: srv.Info["imap"].(string), SMTP: srv.Info["smtp"].(string), User: "owner@example.com", Password: "pw"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fail.failed:
	case <-time.After(10 * time.Second):
		t.Fatal("the store never refused the second message")
	}
	// 10 s is the suite's standing wait for a landing (waitMail); a local session lands
	// two messages in milliseconds.
	until(t, 10*time.Second, "the feed's next session to land the rest", func() bool {
		e.clock.Advance(hour(ctx) / 2) // the feed's retry (feeds.retry)
		return mailCount(e) == 3
	})
}
