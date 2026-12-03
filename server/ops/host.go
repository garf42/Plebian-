package ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// The box's browser is one bundle per release, built by CI from server/browser/bundle:
// Node.js, Playwright MCP and the Chromium that Playwright pins, checked by its .sha256.

// BrowserSum is the sha256 of the bundle released with this program, stamped at build
// time (-ldflags -X); when set, only that bundle is taken, whatever the release holds now.
var BrowserSum = ""

// BrowserAsset is the release asset holding the browser bundle for an architecture.
func BrowserAsset(goarch string) string { return "plebian-browser-linux-" + goarch + ".tar.gz" }

// browserParts are the bundle's directories laid down whole under the root's browser/.
var browserParts = []string{"chromium", "node", "mcp"}

// BrowserSums is the sums file of the bundle installed under a browser directory.
func BrowserSums(browser string) string { return filepath.Join(browser, "bundle.sha256sums") }

// FetchBrowser downloads the bundle at url (an https URL or an absolute path, its .sha256
// beside it), checks it, unpacks it under dir and returns the bundle's browser directory,
// its sums file written there.
func FetchBrowser(ctx context.Context, url, dir string) (string, error) {
	tgz, err := fetchCandidate(ctx, url)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(tgz)
	sum := hex.EncodeToString(h[:])
	if BrowserSum != "" && sum != BrowserSum {
		return "", fmt.Errorf("the browser bundle is not the one released with this program")
	}
	if err := unpack(tgz, dir); err != nil {
		return "", err
	}
	b := filepath.Join(dir, "browser")
	for _, p := range []string{"node/bin/node", "mcp/node_modules/@playwright/mcp/cli.js"} {
		if _, err := os.Stat(filepath.Join(b, p)); err != nil {
			return "", fmt.Errorf("the browser bundle has no %s", p)
		}
	}
	files, err := treeSums(b, browserParts...)
	if err != nil {
		return "", err
	}
	if err := writeSums(b, BrowserSums(b), sum, filepath.Base(url), files); err != nil {
		return "", err
	}
	return b, nil
}

// BrowserKept reports whether the browser installed under browser is the bundle at url
// as released, whole: the sum stamped into this program (else the .sha256 published
// beside the bundle) is the one it was laid down from, and every file it laid down
// still hashes as it did. Only the small .sha256 is read.
func BrowserKept(ctx context.Context, url, browser string) bool {
	pin := BrowserSum
	if pin == "" {
		var err error
		if pin, err = publishedSum(ctx, url); err != nil {
			return false
		}
	}
	return sumsMatch(browser, BrowserSums(browser), pin)
}

// hostPrograms are programs the box's own system provides to the tools sandbox (it
// binds the host read-only), by the Debian package that ships each.
var hostPrograms = []struct{ program, pkg string }{
	{"pdftotext", "poppler-utils"}, // the agent reads a mailed PDF with it (A10)
}

// missingLibs lists the shared libraries the dynamic loader cannot find for bin.
func missingLibs(bin string) ([]string, error) {
	out, err := exec.Command("ldd", bin).CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("ldd %s: %v", bin, err)
	}
	var miss []string
	for _, l := range strings.Split(string(out), "\n") {
		if strings.Contains(l, "not found") {
			miss = append(miss, strings.TrimSpace(strings.SplitN(l, "=>", 2)[0]))
		}
	}
	return miss, nil
}

func aptInstall(out io.Writer, pkgs ...string) error {
	if _, err := exec.LookPath("apt-get"); err != nil {
		return fmt.Errorf("no apt-get on this box; install %s with its package manager", strings.Join(pkgs, " "))
	}
	env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	for _, args := range [][]string{{"update", "-qq"}, append([]string{"install", "-y", "-qq", "--no-install-recommends"}, pkgs...)} {
		cmd := exec.Command("apt-get", args...)
		cmd.Env = env
		var b bytes.Buffer
		cmd.Stdout, cmd.Stderr = &b, &b
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("apt-get %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(b.String()))
		}
	}
	fmt.Fprintln(out, "installed from the system's packages:", strings.Join(pkgs, " "))
	return nil
}

// EnsureHost puts on the box what its programs need from the system: the host programs
// above, and the libraries the browser bundle's Chromium links against (Playwright's own
// list for this distribution, which also brings fonts and Xvfb), run only when the loader
// finds some missing. browser is the bundle's directory (chromium/, node/, mcp/), checked
// before it is handed to the server's account; empty when no browser is installed. It
// changes nothing when everything is present. The packages stay when Plebian is
// uninstalled: other software may use them.
func EnsureHost(out io.Writer, browser string) error {
	var pkgs []string
	for _, h := range hostPrograms {
		if _, err := exec.LookPath(h.program); err != nil {
			pkgs = append(pkgs, h.pkg)
		}
	}
	if len(pkgs) > 0 {
		if err := aptInstall(out, pkgs...); err != nil {
			return err
		}
	}
	if browser == "" {
		return nil
	}
	chrome, _ := filepath.Glob(filepath.Join(browser, "chromium", "*", "chrome"))
	if len(chrome) != 1 {
		return fmt.Errorf("the browser bundle holds %d Chromium builds, not one", len(chrome))
	}
	miss, err := missingLibs(chrome[0])
	if err != nil || len(miss) == 0 {
		return err
	}
	cmd := exec.Command(filepath.Join(browser, "node", "bin", "node"), filepath.Join(browser, "mcp", "node_modules", "playwright", "cli.js"), "install-deps", "chromium")
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Chromium's libraries (%s): playwright install-deps: %v: %s", strings.Join(miss, " "), err, strings.TrimSpace(b.String()))
	}
	if still, _ := missingLibs(chrome[0]); len(still) > 0 {
		sort.Strings(still)
		return fmt.Errorf("Chromium still lacks %s after installing its libraries", strings.Join(still, " "))
	}
	fmt.Fprintln(out, "installed Chromium's libraries (Playwright's list):", strings.Join(miss, " "))
	return nil
}
