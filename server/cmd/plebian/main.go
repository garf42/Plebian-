// Command plebian is the one program: install, update, uninstall, serve, pair, backup,
// restore, replay, the tools user's runner, the install-time access check and the deploy
// helper. The nightly backup and the brief's updates run inside serve.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	// The zone database travels in the program: --tz and the owner's day cut work on a
	// box without the system's tzdata (minimal images; the 4 am cut, src.owner).
	_ "time/tzdata"

	"github.com/skip2/go-qrcode"

	"plebian/server/api"
	"plebian/server/assemble"
	"plebian/server/audio"
	"plebian/server/browser"
	"plebian/server/budget"
	"plebian/server/clock"
	"plebian/server/config"
	"plebian/server/core"
	"plebian/server/feeds"
	"plebian/server/firmware"
	"plebian/server/grammar"
	"plebian/server/loop"
	"plebian/server/models"
	"plebian/server/ops"
	"plebian/server/recall"
	"plebian/server/speech"
	"plebian/server/store"
	"plebian/server/tools"
	"plebian/server/underlay"
	"plebian/server/watch"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: plebian install|update|uninstall|serve|pair|backup|restore|replay|runner|version [flags]")
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "version":
		fmt.Println(api.Version, api.Commit)
	case "install", "update":
		err = install(cmd, args)
	case "uninstall":
		fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
		root := fs.String("root", "/opt/plebian", "Plebian's root directory")
		fs.Parse(args)
		err = ops.Uninstall(ops.Root(*root))
	case "serve":
		err = serve(args)
	case "pair":
		err = pair(args)
	case "backup":
		err = backup()
	case "runner":
		err = runner(args)
	case "replay":
		err = replay(args)
	case "access":
		fs := flag.NewFlagSet("access", flag.ExitOnError)
		read := fs.String("read", "", "comma-separated paths every file under which must open for reading")
		write := fs.String("write", "", "comma-separated directories that must take a new file")
		fs.Parse(args)
		split := func(s string) []string {
			if s == "" {
				return nil
			}
			return strings.Split(s, ",")
		}
		err = ops.CheckAccess(split(*read), split(*write))
	case "deploy-helper":
		fs := flag.NewFlagSet("deploy-helper", flag.ExitOnError)
		root := fs.String("root", "", "the root being updated")
		from := fs.String("from", "", "the unpacked candidate (bin, lib)")
		expect := fs.String("expect", "", "the commit the candidate reports")
		replayed := fs.Int("replayed", 0, "pages replayed identical before the deploy")
		fs.Parse(args)
		err = ops.DeployHelper(ops.Root(*root), *from, *expect, *replayed)
	case "restore":
		fs := flag.NewFlagSet("restore", flag.ExitOnError)
		root := fs.String("root", "/opt/plebian", "the installed root to restore into")
		from := fs.String("from", "", "the restic repository holding the backup")
		keyFile := fs.String("key-file", "", "a file holding the backup key the owner kept (read from stdin when empty)")
		fs.Parse(args)
		var kb []byte
		if *keyFile != "" {
			kb, err = os.ReadFile(*keyFile)
		} else {
			kb, err = io.ReadAll(io.LimitReader(os.Stdin, 4096))
		}
		if err == nil {
			err = ops.Restore(ops.Root(*root), *from, strings.TrimSpace(string(kb)))
		}
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "plebian:", err)
		os.Exit(1)
	}
}

func hostTZ() string {
	if b, err := os.ReadFile("/etc/timezone"); err == nil && strings.TrimSpace(string(b)) != "" {
		return strings.TrimSpace(string(b))
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(l, "zoneinfo/"); i >= 0 {
			return l[i+len("zoneinfo/"):]
		}
	}
	return "UTC"
}

// browserURL is this release's browser bundle: the release named by the build's version
// in the repository it was built in; empty for a build that is not a release.
func browserURL() string {
	if api.Source == "" || !strings.HasPrefix(api.Version, "v") {
		return ""
	}
	return api.Source + "/releases/download/" + api.Version + "/" + ops.BrowserAsset(runtime.GOARCH)
}

// firmwareURL is this release's Omi firmware package (n.firmware), the asset name without its
// extension; empty for a build that is not a release.
func firmwareURL() string {
	if api.Source == "" || !strings.HasPrefix(api.Version, "v") {
		return ""
	}
	return api.Source + "/releases/download/" + api.Version + "/" + firmware.Asset
}

// install lays a root down or, over an installed one, updates it (cmd "update" refuses a
// box without one). Over an installed root, a setting not given on the command line keeps
// the root's value: the same command updates without resetting the owner's zone or tailnet.
func install(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	root := fs.String("root", "/opt/plebian", "Plebian's root directory")
	tz := fs.String("tz", hostTZ(), "the owner's time zone (IANA name)")
	clk := fs.String("clock-source", "", "time endpoint answering {\"unix_ms\"} (tests); empty = host clock")
	texts := fs.String("texts-source", "", "one server standing in for Google's hosts for the texts link (tests); empty = Google")
	noTailnet := fs.Bool("no-tailnet", false, "serve on localhost only (CI)")
	authKey := fs.String("auth-key-file", "", "a Tailscale auth key file, instead of the sign-in link")
	control := fs.String("control-url", "", "a Headscale server's URL (empty = Tailscale)")
	speechFrom := fs.String("speech-from", "", "a directory holding the speech model files instead of downloading them; none skips them")
	browserFrom := fs.String("browser-from", "", "a directory holding chromium/, node/ and mcp/ for the box's browser; empty fetches this release's bundle; none skips it")
	fs.Parse(args)
	r := ops.Root(*root)
	cfg := ops.Config{TZ: *tz, ClockSource: *clk, TextsSource: *texts, Tailnet: !*noTailnet, AuthKeyFile: *authKey, ControlURL: *control}
	if _, err := os.Stat(r.Bin()); err == nil {
		was, err := r.LoadConfig()
		if err != nil {
			return err
		}
		given := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
		for name, keep := range map[string]func(){
			"tz": func() { cfg.TZ = was.TZ }, "clock-source": func() { cfg.ClockSource = was.ClockSource },
			"texts-source": func() { cfg.TextsSource = was.TextsSource }, "no-tailnet": func() { cfg.Tailnet = was.Tailnet },
			"auth-key-file": func() { cfg.AuthKeyFile = was.AuthKeyFile }, "control-url": func() { cfg.ControlURL = was.ControlURL },
		} {
			if !given[name] {
				keep()
			}
		}
	} else if cmd == "update" {
		return fmt.Errorf("no Plebian in %s to update; install it first", r)
	}
	if _, err := time.LoadLocation(cfg.TZ); err != nil {
		return fmt.Errorf("--tz: %v", err)
	}
	if err := ops.Install(ops.InstallOptions{Root: r, Config: cfg, Out: os.Stdout, SpeechFrom: *speechFrom, BrowserFrom: *browserFrom, BrowserURL: browserURL(), FirmwareURL: firmwareURL()}); err != nil {
		return err
	}
	fmt.Println("Plebian is installed in", r)
	if cfg.Tailnet {
		if !waitTailnet(r) {
			fmt.Println("Once this box is on your tailnet, run: sudo", r.Bin(), "pair")
			return nil
		}
	}
	return pairAs(r)
}

// waitTailnet prints the tailnet sign-in link and waits for the server to join.
func waitTailnet(r ops.Root) bool {
	shown := ""
	deadline := time.Now().Add(15 * time.Minute)
	for time.Now().Before(deadline) {
		var a struct{ Tailnet, Login string }
		if b, err := os.ReadFile(r.APIFile()); err == nil {
			json.Unmarshal(b, &a)
		}
		if a.Tailnet != "" {
			fmt.Println("On your tailnet as", a.Tailnet)
			return true
		}
		if a.Login != "" && a.Login != shown {
			fmt.Println("Sign this box into your tailnet:", a.Login)
			shown = a.Login
		}
		time.Sleep(time.Second)
	}
	return false
}

// pairAs makes a pairing code as the server user (the store is its alone) and prints it.
func pairAs(r ops.Root) error {
	if _, err := user.Lookup(ops.ServerUser); err == nil && os.Geteuid() == 0 {
		return asServer(r, "pair")
	}
	return pair(nil)
}

// asServer runs one of the program's commands as the server's account.
func asServer(r ops.Root, cmd string) error {
	c := exec.Command("runuser", "-u", ops.ServerUser, "--", r.Bin(), cmd)
	c.Env = append(os.Environ(), "PLEBIAN_ROOT="+string(r))
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

// serverOnly hands a command run as root to the server's account; run as anyone else
// but that account, it refuses. It reports whether the command was handed over.
func serverOnly(r ops.Root, cmd string) (bool, error) {
	if _, err := user.Lookup(ops.ServerUser); err != nil {
		return false, nil // no accounts: a root laid down for tests
	}
	if os.Geteuid() == 0 {
		return true, asServer(r, cmd)
	}
	if u, err := user.Current(); err == nil && u.Username != ops.ServerUser {
		return false, fmt.Errorf("%s runs as root or as %s", cmd, ops.ServerUser)
	}
	return false, nil
}

// backup runs the nightly backup now, its restore drill after it, as the server's account
// (the store and the backup key are its alone), and prints both statuses.
func backup() error {
	r, err := ops.FromExecutable()
	if err != nil {
		return err
	}
	if handed, err := serverOnly(r, "backup"); handed || err != nil {
		return err
	}
	cfg, err := r.LoadConfig()
	if err != nil {
		return err
	}
	s, err := store.Open(r.Store(), store.DirBlobs{Dir: r.Blobs()})
	if err != nil {
		return err
	}
	defer s.Close()
	ctx := context.Background()
	gr, err := grammar.Open(ctx, s)
	if err != nil {
		return err
	}
	s.SetSpeller(gr)
	bk := &ops.Backup{S: s, Root: r, Secrets: &config.Secrets{Path: r.Secrets()}, Clock: clock.New(cfg.ClockSource), Page: newestPage}
	if err := bk.Once(ctx); err != nil {
		return err
	}
	fmt.Println("backup:", s.Setting(ctx, "backups_status"))
	fmt.Println("restore drill:", s.Setting(ctx, "restore_drill"))
	if strings.HasPrefix(s.Setting(ctx, "restore_drill"), "failed") {
		return fmt.Errorf("the restore drill failed")
	}
	return nil
}

func pair(args []string) error {
	r, err := ops.FromExecutable()
	if err != nil {
		return err
	}
	if handed, err := serverOnly(r, "pair"); handed || err != nil {
		return err
	}
	// The address first: a code is made only for a link the phone can reach.
	host, err := r.PairAddr()
	if err != nil {
		return err
	}
	s, err := store.Open(r.Store(), store.DirBlobs{Dir: r.Blobs()})
	if err != nil {
		return err
	}
	defer s.Close()
	code, err := api.NewPairCode(context.Background(), s, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	uri := fmt.Sprintf("plebian://pair?addr=%s&code=%s", host, code)
	if q, err := qrcode.New(uri, qrcode.Medium); err == nil {
		fmt.Println(q.ToSmallString(false))
	}
	fmt.Println("Pairing code:", code)
	fmt.Println(uri)
	return nil
}

func serve(args []string) error {
	r, err := ops.FromExecutable()
	if err != nil {
		return err
	}
	syscall.Umask(0o077)
	cfg, err := r.LoadConfig()
	if err != nil {
		return err
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)
	dirBlobs := store.DirBlobs{Dir: r.Blobs()}
	blobs := rootBlobs(r)
	s, err := store.Open(r.Store(), blobs)
	if err != nil {
		return err
	}
	defer s.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if s.Setting(ctx, "tz") == "" || s.Setting(ctx, "tz") != cfg.TZ {
		s.SetSetting(ctx, "tz", cfg.TZ)
	}
	gr, err := grammar.Open(ctx, s)
	if err != nil {
		return err
	}
	s.SetSpeller(gr)
	clk := clock.New(cfg.ClockSource)
	secrets := &config.Secrets{Path: r.Secrets()}
	counter := models.NewCounter()
	counter.LoadState([]byte(s.Setting(ctx, "counter")))
	an := &audio.Node{S: s, Clock: clk, NewDecoder: newDecoder, FrameOf: speech.FrameSamples, Log: logger,
		Gap: func(context.Context) time.Duration { return core.Defaults.UsualGap }}
	if eng, err := speech.Load(speech.Models{Dir: r.Speech()}); err != nil {
		logger.Printf("speech: %v", err)
	} else {
		an.E = engine{eng}
	}
	rc := &recall.R{S: s, G: gr, P: core.Defaults}
	hc := tools.HTTPClient()
	runner := tools.Client{Socket: r.RunnerSock()}
	var lp *loop.Loop
	var un *underlay.U
	var ask func(ctx context.Context, text string) error
	usual := func(ctx context.Context) time.Duration { return lp.Usual(ctx) }
	lander := &feeds.Lander{S: s, Clock: clk, Land: func(ctx context.Context, id int64) {
		if err := un.Land(ctx, id); err != nil {
			logger.Printf("landing %d: %v", id, err)
		}
	}}
	feedWatch := func(name string) *watch.Watch {
		return &watch.Watch{S: s, Clock: clk, Feed: name, Ask: func(ctx context.Context, t string) error { return ask(ctx, t) }}
	}
	mailFeed := &feeds.Mail{L: lander, Watch: feedWatch("mail"), Secrets: secrets, Usual: usual, Log: logger}
	calFeed := &feeds.Calendar{L: lander, Watch: feedWatch("calendar"), Secrets: secrets, HTTP: hc, Usual: usual, Log: logger,
		Loc: func(ctx context.Context) *time.Location { return api.Location(ctx, s) }}
	gm := &feeds.Messages{Secrets: secrets, Source: cfg.TextsSource, Life: ctx, Log: logger}
	textsFeed := &feeds.Texts{L: lander, Watch: feedWatch("texts"), Link: gm, Usual: usual, Log: logger}
	gm.Changed = textsFeed.Kick
	signIn, signInCookies, signInRequired := gm.SignIn()
	chrome := r.P("browser", "chromium", "chrome")
	if m, _ := filepath.Glob(r.P("browser", "chromium", "*", "chrome")); len(m) > 0 {
		chrome = m[0]
	}
	box := &browser.Box{Chrome: chrome, Node: r.P("browser", "node", "bin", "node"), Profile: r.P("browser", "profile"), Work: r.Run(), Runner: runner,
		MCPCli: r.P("browser", "mcp", "node_modules", "@playwright", "mcp", "cli.js"),
		// The texts link's Google sign-in, by the owner in the live view (AG-04).
		SignIns: map[string]browser.SignIn{"texts": {URL: signIn, Cookies: signInCookies, Required: signInRequired, Open: gm.SigningIn,
			Hand: func(ctx context.Context, c map[string]string) error { go textsFeed.Connect(ctx, c); return nil }}},
		Draft: func(ctx context.Context, _ int64, reqs []browser.Request) (int64, error) {
			var shown []string
			for _, q := range reqs {
				shown = append(shown, q.Shown())
			}
			return lp.HeldDraft(ctx, strings.Join(shown, "\n\n"))
		},
		// The owner's turn at the wheel ended: an inbound of its own (AG-01).
		HandBack: func(ctx context.Context, page string) {
			if err := lp.Enqueue(ctx, "wheel", page); err != nil {
				logger.Printf("wheel: %v", err)
			}
		}}
	// The API server holds what the app reports (the Omi's live state the omi skill reads
	// with its body), so `use` is built with it.
	srv := &api.Server{S: s, Clock: clk, Log: logger, DataDir: r.P("data"), FirmwareDir: r.Firmware()}
	use := &tools.Use{Runner: runner, Secrets: secrets, HTTP: hc, Live: map[string]func(context.Context) []byte{"omi": srv.Omi},
		Servers: func(ctx context.Context) []tools.Server {
			var ss []tools.Server
			json.Unmarshal([]byte(s.Setting(ctx, "mcp_servers")), &ss)
			return ss
		},
		Add: func(ctx context.Context, sv tools.Server) error {
			var ss []tools.Server
			json.Unmarshal([]byte(s.Setting(ctx, "mcp_servers")), &ss)
			kept := ss[:0]
			for _, x := range ss {
				if x.Name != sv.Name {
					kept = append(kept, x)
				}
			}
			b, _ := json.Marshal(append(kept, sv))
			return s.SetSetting(ctx, "mcp_servers", string(b))
		}}
	reg := tools.NewRegistry(append(loop.CoreTools(s, an.Name, feeds.PutOut(s, runner)),
		browser.Browse{B: box, Model: subModel{&lp}},
		browser.Send{B: box},
		feeds.SendTool{M: mailFeed, Clock: clk},
		feeds.TextTool{T: textsFeed},
		tools.Shell{Write: false, Runner: runner, Secrets: secrets},
		tools.Shell{Write: true, Runner: runner, Secrets: secrets},
		tools.Fetch{HTTP: hc},
		use,
		tools.Search{HTTP: hc, URL: func() string { return s.Setting(context.Background(), "search_url") }},
	)...)
	lp = &loop.Loop{S: s, Clock: clk, P: core.Defaults, Tools: reg, Counter: counter, Secrets: secrets, Log: logger, G: gr,
		Index: rc.Lay,
		A:     &assemble.Assembler{S: s, G: gr, R: rc, P: core.Defaults, Counter: counter},
		R:     rc,
		// The sleep pass: the grammar rebuilds its labels, then recall resamples the
		// covering zero point on them and keeps the store's median word.
		Sleep: func(ctx context.Context) error {
			if err := gr.Sleep(ctx); err != nil {
				return err
			}
			if err := rc.ResampleCover(ctx); err != nil {
				return err
			}
			return rc.KeepMedianWord(ctx)
		},
		OwnClock: map[string]bool{ops.ProposeTool: true},
		// A held draft no longer waiting on the owner lets the browser close (G011).
		Unheld: box.Drop,
		Budget: &budget.Controller{S: s, P: core.Defaults}}
	if err := lp.Init(ctx); err != nil {
		return err
	}
	un = &underlay.U{S: s, G: gr, P: core.Defaults,
		Info: func(ctx context.Context, sym int64) float64 { return rc.Info(ctx, sym, grammar.Thread) },
		Open: func(ctx context.Context, body string) error { return lp.Enqueue(ctx, "landing", body) }}
	lp.Heard = un.Lit
	an.Land = func(ctx context.Context, id int64) {
		if err := un.Land(ctx, id); err != nil {
			logger.Printf("landing %d: %v", id, err)
		}
	}
	ask = func(ctx context.Context, text string) error { return lp.Enqueue(ctx, "question", text) }
	an.Ask = ask
	an.Watch = &watch.Watch{S: s, Clock: clk, Feed: "omi", Ask: ask}
	go an.Watch.Run(ctx)
	for _, w := range []*watch.Watch{mailFeed.Watch, calFeed.Watch, textsFeed.Watch} {
		go w.Run(ctx)
	}
	go mailFeed.Run(ctx)
	go calFeed.Run(ctx)
	go textsFeed.Run(ctx)
	fs := &feeds.Setup{Mail: mailFeed, Cal: calFeed, Texts: textsFeed, SignIn: box.Installed}
	bk := &ops.Backup{S: s, Root: r, Secrets: secrets, Clock: clk, Log: logger, Page: newestPage, Loc: func(ctx context.Context) *time.Location { return api.Location(ctx, s) }}
	go bk.Run(ctx)
	brief := &ops.Brief{S: s, Root: r, Clock: clk, Secrets: secrets, Runner: runner, HTTP: &http.Client{Timeout: 5 * time.Minute}, Repo: api.Source, Log: logger,
		Enqueue: func(ctx context.Context, kind, body string) error { return lp.Enqueue(ctx, kind, body) },
		Trust:   func(ctx context.Context, step string) float64 { return rc.Trust(ctx, []byte(step)) },
		Usual:   usual,
		Ask:     func(ctx context.Context, t string) error { return ask(ctx, t) },
		ReplayModel: func(ctx context.Context, since time.Time, provider, model string) (int, []string, error) {
			rt, err := api.ModelRoute(ctx, s, secrets, provider, model)
			if err != nil {
				return 0, nil, err
			}
			same, differ, err := lp.ReplayModel(ctx, since, rt)
			var out []string
			for _, d := range differ {
				out = append(out, d.String())
			}
			return same, out, err
		},
		SwitchModel: api.ModelSwitcher(s, lp.Wake),
		Models: func(ctx context.Context) []string {
			var ps map[string]struct {
				Models []models.ModelInfo `json:"models"`
			}
			json.Unmarshal([]byte(s.Setting(ctx, "providers")), &ps)
			var out []string
			for id, p := range ps {
				for _, m := range p.Models {
					out = append(out, id+" "+m.ID)
				}
			}
			sort.Strings(out)
			return out
		}}
	reg.Add(brief.Propose())
	go brief.Run(ctx)
	srv.Hooks.Week = brief.Week
	srv.Hooks.Decided = brief.Wake
	ms := &api.ModelSetup{A: srv, Secrets: secrets}
	srv.Hooks.Wake = lp.Wake
	srv.Hooks.Admin = func(ctx context.Context, dev, action string, body []byte) error {
		var a struct {
			Step      string `json:"step"`
			Nonce     string `json:"nonce"`
			Candidate string `json:"candidate"`
			Item      string `json:"item"`
		}
		if err := json.Unmarshal(body, &a); err != nil {
			return err
		}
		switch action {
		case "grant":
			return lp.Grant(ctx, a.Step, dev+":"+a.Nonce)
		case "deploy":
			// What the deploy names is checked while the owner's request is open, so a
			// deploy that cannot go is refused to the app, not dropped later (API.md).
			if (a.Item == "") == (a.Candidate == "") {
				return fmt.Errorf("a deploy names a ready item or a candidate")
			}
			if a.Candidate != "" && !filepath.IsAbs(a.Candidate) && !strings.HasPrefix(a.Candidate, "https://") {
				return fmt.Errorf("a candidate is an absolute path or an https URL")
			}
			if a.Item != "" {
				w, err := brief.Week(ctx)
				if err != nil {
					return err
				}
				// Checked, so a brief reshaped elsewhere refuses the deploy (and the seam
				// driver goes red) instead of panicking in the owner's request.
				m, _ := w.(map[string]any)
				items, _ := m["brief"].([]ops.Item)
				ready := false
				for _, it := range items {
					ready = ready || it.ID == a.Item && it.State == "ready"
				}
				if !ready {
					return fmt.Errorf("%s is not a candidate ready to deploy", a.Item)
				}
			}
			go func() {
				// Replayed again on the store as it is now; a difference the owner has not
				// approved blocks it and waits in the brief (PL-06).
				dctx := context.WithoutCancel(ctx)
				if err := brief.Deploy(dctx, a.Item, a.Candidate, func(dir, commit string, n int) error { return ops.Deploy(r, dir, commit, n) }); err != nil {
					ops.WriteDeploy(r, ops.DeployState{State: "blocked", Detail: err.Error()})
				}
			}()
			return nil
		}
		return fmt.Errorf("unknown admin action %q", action)
	}
	srv.Hooks.Browser = box.Live
	srv.Hooks.AudioLive = an.LiveHandler
	srv.Hooks.AudioFile = an.FileHandler
	srv.Hooks.OmiState = func(ctx context.Context, _ string, b []byte) error { return an.OmiState(ctx, b) }
	srv.Hooks.Setup = func(w http.ResponseWriter, req *http.Request, card string) {
		if card == "storage" {
			var b struct {
				Bucket *store.Bucket `json:"bucket"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20)).Decode(&b); err != nil || b.Bucket == nil || b.Bucket.Endpoint == "" || b.Bucket.Bucket == "" {
				http.Error(w, "a bucket (endpoint, bucket, key, secret, region) is required", http.StatusBadRequest)
				return
			}
			s3 := store.S3Blobs{B: *b.Bucket, HTTP: &http.Client{Timeout: 5 * time.Minute}}
			// The bucket is checked with a write and a read before anything moves.
			probe := []byte("plebian bucket check")
			if sha, err := s3.Put(req.Context(), probe); err != nil {
				http.Error(w, "the bucket refused a write: "+err.Error(), http.StatusBadGateway)
				return
			} else if got, err := s3.Get(req.Context(), sha); err != nil || string(got) != string(probe) {
				http.Error(w, "the bucket did not return what was written", http.StatusBadGateway)
				return
			}
			bb, _ := json.Marshal(b.Bucket)
			if err := secrets.Set("bucket", string(bb)); err != nil {
				http.Error(w, "", http.StatusInternalServerError)
				return
			}
			blobs.Use(s3) // new originals go to the bucket from here on
			n, err := store.MoveToBucket(req.Context(), dirBlobs, s3)
			if err != nil {
				http.Error(w, fmt.Sprintf("moved %d originals, then: %v", n, err), http.StatusBadGateway)
				return
			}
			s.SetSetting(req.Context(), "bucket", b.Bucket.Endpoint+"/"+b.Bucket.Bucket)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "moved": n})
			return
		}
		if card == "backups" {
			var b struct {
				SecondDisk string `json:"second_disk"`
				Offsite    string `json:"offsite"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20)).Decode(&b); err != nil {
				http.Error(w, "", http.StatusBadRequest)
				return
			}
			key, err := bk.Setup(req.Context(), b.SecondDisk, b.Offsite)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"key": key}) // shown once; the owner keeps it
			return
		}
		if card == "updates" {
			var b struct {
				GitHubToken string `json:"github_token"`
				Mechanic    string `json:"mechanic"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20)).Decode(&b); err != nil {
				http.Error(w, "", http.StatusBadRequest)
				return
			}
			if b.GitHubToken != "" {
				prev := secrets.Get(ops.GitHubTokenSecret)
				if err := secrets.Set(ops.GitHubTokenSecret, strings.TrimSpace(b.GitHubToken)); err != nil {
					http.Error(w, "", http.StatusInternalServerError)
					return
				}
				// The token is checked against the repository before it is kept.
				if err := brief.CheckUpdates(req.Context()); err != nil {
					secrets.Set(ops.GitHubTokenSecret, prev)
					http.Error(w, "the repository did not answer with that token: "+err.Error(), http.StatusBadGateway)
					return
				}
			}
			s.SetSetting(req.Context(), "mechanic", strings.TrimSpace(b.Mechanic))
			status := "not set"
			if secrets.Get(ops.GitHubTokenSecret) != "" {
				status = "issues on " + api.Source
				if b.Mechanic != "" {
					status = "mechanic on " + api.Source
				}
			}
			s.SetSetting(req.Context(), "updates_status", status)
			brief.Wake()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": status})
			return
		}
		if !ms.Handle(w, req) && !fs.Handle(w, req) {
			http.Error(w, "", http.StatusNotImplemented)
		}
	}
	srv.Hooks.SetupCards = func(ctx context.Context) (any, error) {
		cards := append(ms.Cards(ctx), fs.Cards(ctx)...)
		if d, ok := ops.ReadDeploy(r); ok {
			for _, c := range cards {
				if c["id"] == "updates" {
					c["status"] = fmt.Sprintf("%s %s at %s: %s", d.State, d.Version, d.At, d.Detail)
				}
			}
		}
		return map[string]any{"cards": cards}, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 30 * time.Second}
	go hs.Serve(ln)
	var apiMu sync.Mutex
	apiState := map[string]string{"addr": ln.Addr().String(), "tailnet": "", "login": ""}
	writeAPI := func(k, v string) error {
		apiMu.Lock()
		defer apiMu.Unlock()
		apiState[k] = v
		b, _ := json.Marshal(apiState)
		tmp := r.APIFile() + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, r.APIFile())
	}
	if err := writeAPI("addr", ln.Addr().String()); err != nil {
		return err
	}
	logger.Printf("serving on %s", ln.Addr())
	if cfg.Tailnet {
		key := ""
		if cfg.AuthKeyFile != "" {
			if b, err := os.ReadFile(cfg.AuthKeyFile); err == nil {
				key = strings.TrimSpace(string(b))
			}
		}
		tn := &api.Tailnet{Dir: r.Tailnet(), Hostname: "plebian", AuthKey: key, ControlURL: cfg.ControlURL, Log: logger,
			OnLogin: func(u string) { writeAPI("login", u) },
			OnUp:    func(a string) { writeAPI("login", ""); writeAPI("tailnet", a) }}
		go func() {
			// HTTP's default port (RFC 9110 §4.2.1) on the tailnet's own netstack: the
			// address the phone paired with stays the same across restarts and updates.
			if err := tn.Serve(ctx, 80, srv.Handler()); err != nil && ctx.Err() == nil {
				logger.Printf("tailnet: %v", err)
			}
		}()
	}
	go lp.Run(ctx)
	ops.Notify("READY=1")
	stop := make(chan struct{})
	go ops.Heartbeat(func() bool { return s.DB.PingContext(ctx) == nil }, stop)
	<-ctx.Done()
	close(stop)
	sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer scancel()
	hs.Shutdown(sctx)
	os.Remove(r.APIFile())
	return nil
}

// runner is the tools user's service: it keeps the socket the server hands calls over
// and runs each inside bubblewrap (the release's own bwrap, else the host's).
func runner(args []string) error {
	r, err := ops.FromExecutable()
	if err != nil {
		return err
	}
	syscall.Umask(0o007)
	bw := r.P("bin", "bwrap")
	if _, err := os.Stat(bw); err != nil {
		bw = "/usr/bin/bwrap"
	}
	os.Remove(r.RunnerSock())
	ln, err := net.Listen("unix", r.RunnerSock())
	if err != nil {
		return err
	}
	os.Chmod(r.RunnerSock(), 0o660)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	return (&tools.Runner{Workspace: r.Workspace(), Outside: r.Outside(), Bwrap: bw}).Serve(ctx, ln)
}

// rootBlobs is the root's blob store: its directory, or the owner's bucket once one is set.
func rootBlobs(r ops.Root) *store.SwitchBlobs {
	blobs := store.NewSwitchBlobs(store.DirBlobs{Dir: r.Blobs()})
	var bucket store.Bucket
	if json.Unmarshal([]byte((&config.Secrets{Path: r.Secrets()}).Get("bucket")), &bucket) == nil && bucket.Bucket != "" {
		blobs.Use(store.S3Blobs{B: bucket, HTTP: &http.Client{Timeout: 5 * time.Minute}})
	}
	return blobs
}

// replay --verify rebuilds every sealed turn and heard row from its spelling and checks
// each against the hash fixed at seal (TP-T14).
func replay(args []string) error {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	verify := fs.Bool("verify", false, "rebuild every sealed turn and heard row and check its hash")
	pages := fs.String("pages", "", "render every page from this date (YYYY-MM-DD) to the newest and print each page's sha256")
	path := fs.String("store", "", "a store file other than the root's (a restored copy)")
	fs.Parse(args)
	r, err := ops.FromExecutable()
	if err != nil {
		return err
	}
	p := r.Store()
	if *path != "" {
		p = *path
	}
	s, err := store.Open(p, rootBlobs(r))
	if err != nil {
		return err
	}
	defer s.Close()
	gr, err := grammar.Open(context.Background(), s)
	if err != nil {
		return err
	}
	s.SetSpeller(gr)
	if *pages != "" {
		return replayPages(s, *pages)
	}
	if !*verify {
		return fmt.Errorf("replay: say what to replay (--verify or --pages)")
	}
	t, h, verr := s.Verify(context.Background())
	out := map[string]any{"turns": t, "heard": h, "ok": verr == nil}
	if verr != nil {
		out["error"] = verr.Error()
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	if verr != nil {
		return verr
	}
	return nil
}

// newestDay is the page of the store's newest event, else "".
func newestDay(ctx context.Context, s *store.Store) string {
	var last string
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(at),'') FROM events`).Scan(&last)
	t, err := time.Parse(time.RFC3339Nano, last)
	if err != nil {
		return ""
	}
	return api.DayOf(t, api.Location(ctx, s))
}

// newestPage is a store's newest page as the API serves it (the restore drill's replay).
func newestPage(ctx context.Context, s *store.Store) (string, []byte, error) {
	day := newestDay(ctx, s)
	if day == "" {
		return "", nil, fmt.Errorf("the store holds no page")
	}
	p, err := (&api.Server{S: s, Clock: clock.System{}}).Page(ctx, day)
	if err != nil {
		return day, nil, err
	}
	b, err := json.Marshal(p)
	return day, b, err
}

// replayPages prints "<date> <sha256 of the page as served>" for each page from since to
// the newest event's page, then "turn <n> <sha256>" for each exchange's opening request
// since then (Loop.Requests): the update replay runs this with both programs on one snapshot.
func replayPages(s *store.Store, since string) error {
	ctx := context.Background()
	a := &api.Server{S: s, Clock: clock.System{}}
	loc := api.Location(ctx, s)
	end := since
	if d := newestDay(ctx, s); d != "" {
		end = d
	}
	d, err := time.ParseInLocation("2006-01-02", since, loc)
	if err != nil {
		return err
	}
	for day := d.Format("2006-01-02"); day <= end; day = d.Format("2006-01-02") {
		p, err := a.Page(ctx, day)
		if err != nil {
			return err
		}
		b, _ := json.Marshal(p)
		h := sha256.Sum256(b)
		fmt.Printf("%s %x\n", day, h)
		d = d.AddDate(0, 0, 1)
	}
	// Then each request since the first page's start, as the owner lived it (PL-06).
	from, _, err := api.DayRange(since, loc)
	if err != nil {
		return err
	}
	reqs, err := (&loop.Loop{S: s, P: core.Defaults}).Requests(ctx, from)
	for _, r := range reqs {
		fmt.Println(r)
	}
	return err
}

// subModel is the sub-agents' model, read through the loop once it exists (the tools are
// registered before the loop is built).
type subModel struct{ lp **loop.Loop }

func (m subModel) B(ctx context.Context) int { return (*m.lp).SubModel().B(ctx) }
func (m subModel) Count(ctx context.Context, r models.Request) (int, error) {
	return (*m.lp).SubModel().Count(ctx, r)
}
func (m subModel) CountText(b []byte) int { return (*m.lp).SubModel().CountText(b) }
func (m subModel) Send(ctx context.Context, r models.Request) (models.Response, error) {
	return (*m.lp).SubModel().Send(ctx, r)
}
