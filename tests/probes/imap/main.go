// Probe: go-imap v2 as the mail feed drives it (server/feeds Mail: LOGIN, SELECT
// read-only, UID FETCH n:* BODY.PEEK[] with INTERNALDATE, IDLE with unilateral EXISTS)
// against Dovecot, an IMAP server not built on go-imap (the mail fixture is, so the feed's
// tests cannot tell the library from the fixture).
//
// Dimensions: a year of mail already in INBOX when the account is connected, at 122
// messages a day (Radicati Group, Email Statistics Report 2015-2019: business email sent
// and received per user per day in 2015; the sent share makes it an upper bound for an
// inbox), then one day's 122 appended back to back while the feed idles. The messages
// are A10's two shapes in turn: a plain note and an invoice with its PDF. Dovecot runs
// on loopback, in its official image or the host's package. Run twice; everything but the
// timings must match (the "same" hash covers it).
//
//	go run ./tests/probes/imap [-image dovecot/dovecot:2.3.21 | -dovecot "sudo -n /usr/sbin/dovecot"]
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"plebian/server/clock"
	"plebian/server/config"
	"plebian/server/feeds"
	"plebian/server/grammar"
	"plebian/server/store"
	"plebian/tests/fixtures"
)

// perDay is Radicati's 2015 figure (see above).
const perDay = 122

// reaction is how long anything may take to react before the probe calls it stuck: the
// 60 s the acceptance harness allows the server for any reaction.
const reaction = 60 * time.Second

var ctx = context.Background()

func main() {
	image := flag.String("image", "dovecot/dovecot:2.3.21", "the Dovecot image, run with docker")
	direct := flag.String("dovecot", "", "instead of the image, this command runs the host's Dovecot (as root), e.g. \"sudo -n /usr/sbin/dovecot\"")
	days := flag.Int("days", 365, "days of mail in INBOX before the feed connects")
	flag.Parse()
	dir, _ := os.MkdirTemp("", "imap-probe-")
	os.Chmod(dir, 0o755) // Dovecot's own accounts reach its sockets under it
	cleanup = append(cleanup, func() { os.RemoveAll(dir) })

	// The mailbox: a year of maildir files, INTERNALDATE their mtimes, owned by the mail uid.
	uid := os.Getuid()
	if uid == 0 {
		uid = 1000 // Dovecot serves no mail as root; the image's vmail
	}
	cur := filepath.Join(dir, "mail", "owner", "Maildir", "cur")
	for _, d := range []string{cur, filepath.Join(filepath.Dir(cur), "new"), filepath.Join(filepath.Dir(cur), "tmp")} {
		must(os.MkdirAll(d, 0o700))
	}
	start := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	n := *days * perDay
	var bytesIn int64
	for i := 0; i < n; i++ {
		at := start.Add(time.Duration(i) * 24 * time.Hour / perDay)
		raw := message(i, at)
		bytesIn += int64(len(raw))
		p := filepath.Join(cur, fmt.Sprintf("%010d.M%06dP1.probe,S=%d:2,", at.Unix(), i, len(raw)))
		must(os.WriteFile(p, raw, 0o600))
		must(os.Chtimes(p, at, at))
	}
	port := free()
	home, extra := "/srv/mail", ""
	if *direct != "" {
		home, extra = filepath.Join(dir, "mail"), "base_dir="+filepath.Join(dir, "run")+"\n"
	}
	conf := fmt.Sprintf(`mail_home=%s/%%Lu
mail_location=maildir:~/Maildir
mail_uid=%d
mail_gid=%d
first_valid_uid=%d
last_valid_uid=%d
protocols=imap
listen=127.0.0.1
ssl=no
disable_plaintext_auth=no
auth_mechanisms=plain login
passdb {
  driver=static
  args=password=pw
}
namespace {
  inbox=yes
  separator=/
}
service imap-login {
  inet_listener imap {
    address=127.0.0.1
    port=%d
  }
}
log_path=/dev/null
%s`, home, uid, uid, uid, uid, port, extra)
	confPath := filepath.Join(dir, "dovecot.conf")
	must(os.WriteFile(confPath, []byte(conf), 0o644))
	if os.Getuid() == 0 {
		must(exec.Command("chown", "-R", fmt.Sprintf("%d:%d", uid, uid), filepath.Join(dir, "mail")).Run())
	}
	if w := strings.Fields(*direct); len(w) > 0 {
		cmd := exec.Command(w[0], append(w[1:], "-F", "-c", confPath)...)
		must(cmd.Start())
		cleanup = append(cleanup, func() { exec.Command(w[0], append(w[1:], "-c", confPath, "stop")...).Run(); cmd.Wait() })
	} else {
		name := fmt.Sprintf("imap-probe-%d", os.Getpid())
		if out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "--network", "host", "--user", "0",
			"-v", confPath+":/etc/dovecot/dovecot.conf:ro", "-v", filepath.Join(dir, "mail")+":/srv/mail", *image).CombinedOutput(); err != nil {
			fail(fmt.Errorf("docker run: %v: %s", err, out))
		}
		cleanup = append(cleanup, func() { exec.Command("docker", "rm", "-f", name).Run() })
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ver := greeting(addr)

	// The feed, as the server runs it, on a fresh store.
	s, err := store.Open(filepath.Join(dir, "store.db"), store.DirBlobs{Dir: filepath.Join(dir, "blobs")})
	must(err)
	g, err := grammar.Open(ctx, s)
	must(err)
	s.SetSpeller(g)
	l := &feeds.Lander{S: s, Clock: clock.System{}}
	// The owner's usual time to answer, as tests/feeds sets it: its half (the feed's look
	// again) is far past the reaction time, so whatever lands here landed by push.
	hour := func(context.Context) time.Duration { return time.Hour }
	m := &feeds.Mail{L: l, Secrets: &config.Secrets{Path: filepath.Join(dir, "secrets.json")}, Usual: hour, Log: log.New(os.Stderr, "feed: ", log.Lmicroseconds)}
	acct := feeds.Account{IMAP: addr, SMTP: addr, User: "owner", Password: "pw"}
	peak := make(chan uint64, 1)
	stop := sampleHeap(peak)
	// The server's order: the feed runs from start, then Settings → Mail connects it.
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { m.Run(rctx); close(done) }()
	t0 := time.Now()
	must(m.Connect(ctx, acct))
	backfill := waitRows(s, n)
	tBackfill := time.Since(t0)

	// A day's mail appended while the feed idles: each lands once, as pushed.
	var lat []time.Duration
	for i := 0; i < perDay; i++ {
		at := time.Now()
		appendMsg(addr, message(n+i, at.UTC().Truncate(time.Second)))
		got := waitRows(s, backfill+i+1)
		lat = append(lat, time.Since(at))
		if got != backfill+i+1 {
			break
		}
	}
	pushed := count(s) - backfill
	close(stop)
	heap := <-peak

	// A restart lands nothing again: one more message, appended after it, is the only row
	// it adds (the sync lands older UIDs first).
	cancel()
	<-done
	rctx, cancel = context.WithCancel(ctx)
	done = make(chan struct{})
	go func() { m.Run(rctx); close(done) }()
	appendMsg(addr, message(n+perDay, time.Now().UTC().Truncate(time.Second)))
	again := waitRows(s, backfill+pushed+1) - backfill - pushed - 1
	cancel()
	<-done

	// Every landed row is one message, at its INTERNALDATE.
	var distinct, atMatch int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT ext) FROM heard WHERE source='mail'`).Scan(&distinct)
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM heard WHERE source='mail' AND at=?`, start.Format(time.RFC3339Nano)).Scan(&atMatch)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	det := map[string]any{"server": ver, "in_inbox": n, "landed_at_connect": backfill, "appended": perDay, "landed_by_push": pushed,
		"landed_on_restart": again, "distinct_exts": distinct, "first_at_internaldate": atMatch == 1}
	b, _ := json.Marshal(det)
	h := sha256.Sum256(b)
	det["same"] = hex.EncodeToString(h[:8])
	det["arch"] = runtime.GOARCH
	det["inbox_mb"] = float64(bytesIn*10/(1<<20)) / 10
	det["connect_to_landed_s"] = float64(int(tBackfill.Seconds()*10)) / 10
	det["peak_heap_mb"] = heap >> 20
	if b, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[0] == "VmHWM:" {
				var kb int
				fmt.Sscan(f[1], &kb)
				det["peak_rss_mb"] = kb >> 10
			}
		}
	}
	if len(lat) > 0 {
		det["push_ms_median"] = lat[len(lat)/2].Milliseconds()
		det["push_ms_max"] = lat[len(lat)-1].Milliseconds()
	}
	j, _ := json.Marshal(det)
	fmt.Println(string(j))
	if backfill != n || pushed != perDay || again != 0 || distinct != n+perDay+1 {
		exit(1)
	}
	exit(0)
}

// cleanup runs on every exit: the container and the temporary mailbox go.
var cleanup []func()

func exit(code int) {
	for i := len(cleanup) - 1; i >= 0; i-- {
		cleanup[i]()
	}
	os.Exit(code)
}

// message is the i-th message: A10's note and A10's invoice with its PDF, in turn.
func message(i int, at time.Time) []byte {
	head := fmt.Sprintf("Message-ID: <probe-%d@example.com>\r\nDate: %s\r\nTo: owner@example.com\r\n", i, at.Format(time.RFC1123Z))
	if i%2 == 0 {
		return []byte(head + fmt.Sprintf("From: Dale <dale@quarry.example>\r\nSubject: Gravel %d\r\n\r\nCan I bring the gravel Wednesday?\r\n", i))
	}
	pdf := base64.StdEncoding.EncodeToString(fixtures.PDF(fixtures.InvoiceLines))
	var lines []string
	for len(pdf) > 76 {
		lines, pdf = append(lines, pdf[:76]), pdf[76:]
	}
	lines = append(lines, pdf)
	return []byte(head + fmt.Sprintf("From: Vendor AP <ap@vendor.example>\r\nSubject: Invoice %d\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"b1\"\r\n\r\n", i) +
		"--b1\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nPlease find the invoice attached.\r\n" +
		"--b1\r\nContent-Type: application/pdf; name=\"invoice.pdf\"\r\nContent-Disposition: attachment; filename=\"invoice.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		strings.Join(lines, "\r\n") + "\r\n--b1--\r\n")
}

// greeting waits for the server's greeting and returns its first line.
func greeting(addr string) string {
	deadline := time.Now().Add(reaction)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			l, _ := bufio.NewReader(c).ReadString('\n')
			c.Close()
			if strings.HasPrefix(l, "* OK") {
				return strings.TrimSpace(l)
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	fail(fmt.Errorf("no IMAP greeting at %s", addr))
	return ""
}

// appendMsg delivers one message over a plain IMAP connection of its own (LOGIN, APPEND),
// so the sender side uses no go-imap.
func appendMsg(addr string, raw []byte) {
	c, err := net.Dial("tcp", addr)
	must(err)
	defer c.Close()
	r := bufio.NewReader(c)
	r.ReadString('\n')
	expect := func(tag string) {
		for {
			l, err := r.ReadString('\n')
			must(err)
			if strings.HasPrefix(l, tag+" ") {
				if !strings.HasPrefix(l, tag+" OK") {
					fail(fmt.Errorf("%s", l))
				}
				return
			}
			if strings.HasPrefix(l, "+") && tag == "+" {
				return
			}
		}
	}
	fmt.Fprintf(c, "a LOGIN owner pw\r\n")
	expect("a")
	fmt.Fprintf(c, "b APPEND INBOX {%d}\r\n", len(raw))
	expect("+")
	c.Write(append(raw, '\r', '\n'))
	expect("b")
	fmt.Fprintf(c, "c LOGOUT\r\n")
}

func count(s *store.Store) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM heard WHERE source='mail'`).Scan(&n)
	return n
}

// waitRows waits until n mail rows have landed or the count stops growing for the
// reaction time, and returns the count.
func waitRows(s *store.Store, n int) int {
	last, still := -1, time.Now()
	for {
		c := count(s)
		if c >= n {
			return c
		}
		if c != last {
			last, still = c, time.Now()
		} else if time.Since(still) > reaction {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sampleHeap(peak chan<- uint64) chan struct{} {
	stop := make(chan struct{})
	go func() {
		var max uint64
		var ms runtime.MemStats
		for {
			runtime.ReadMemStats(&ms)
			if ms.HeapInuse > max {
				max = ms.HeapInuse
			}
			select {
			case <-stop:
				peak <- max
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	return stop
}

func free() int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func must(err error) {
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "probe:", err)
	exit(1)
}
