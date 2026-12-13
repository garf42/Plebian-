// Probe: server/store's S3Blobs (path-style PUT, GET and HEAD signed with AWS Signature
// Version 4 in the header form) against MinIO, an S3-compatible server the build did not
// write (the S3 fixture, tests/fixtures/s3, is the build's own verifier, so A18 and
// tests/store cannot tell S3Blobs's signing from the fixture's reading of it).
//
// Dimensions: a day of mail originals moved into the bucket as the server's storage setup
// moves them (store.MoveToBucket), 122 of them (Radicati Group's 2015 figure) in two shapes
// in turn, a plain note and an invoice with its PDF; then one offline upload at
// audio.MaxFile, the Omi's 512 MB of storage, which the server puts whole; then what the
// bucket must refuse or answer absent. MinIO serves a region of its own (MINIO_SITE_REGION),
// so the region S3Blobs signs with is read too. Run twice; everything but the timings must
// match (the "same" hash covers it). It exits 1 unless every outcome holds: all moved and
// none left, the upload read back equal, found, and not written again, the absent object
// neither found nor read, PUT with another secret answered 403 and GET with another region
// 400 (the codes S3 gives for SignatureDoesNotMatch and AuthorizationHeaderMalformed).
//
//	go run ./tests/probes/s3 -minio <the minio program>
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"plebian/server/audio"
	"plebian/server/store"
	"plebian/tests/fixtures"
)

// perDay is Radicati's 2015 figure: business email sent and received per user per day
// (The Radicati Group, Email Statistics Report, 2015-2019).
const perDay = 122

// region is one of AWS's other than us-east-1, the one S3Blobs falls back to: any such
// serves, so that a region the server failed to sign with is refused.
const region = "eu-central-1"

var ctx = context.Background()

func main() {
	bin := flag.String("minio", "minio", "the MinIO server program")
	flag.Parse()
	dir, err := os.MkdirTemp("", "s3-probe-")
	must(err)
	defer os.RemoveAll(dir)
	var out, failed []string
	hold := func(ok bool, what string) {
		if !ok {
			failed = append(failed, what)
		}
	}
	say := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		out = append(out, line)
		fmt.Println("PROBE " + line)
	}
	if bi, err := buildinfo.ReadFile(*bin); err == nil {
		fmt.Printf("PROBE minio %s %s (%s)\n", bi.Main.Path, bi.Main.Version, bi.GoVersion)
	}

	// MinIO on loopback over one drive, the bucket made as a top-level directory before it
	// starts (MinIO serves each such directory as a bucket); its key pair is fresh each run.
	key, secret := fixtures.Secret(10), fixtures.Secret(20)
	data := filepath.Join(dir, "data")
	must(os.MkdirAll(filepath.Join(data, "owner-bucket"), 0o755))
	addr := "127.0.0.1:" + free()
	cmd := exec.Command(*bin, "server", "--quiet", "--address", addr, "--console-address", "127.0.0.1:"+free(), data)
	cmd.Env = append(os.Environ(), "MINIO_ROOT_USER="+key, "MINIO_ROOT_PASSWORD="+secret, "MINIO_SITE_REGION="+region)
	cmd.Stderr = os.Stderr
	must(cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	ready := time.Now().Add(time.Minute)
	for {
		if r, err := http.Get("http://" + addr + "/minio/health/ready"); err == nil && r.StatusCode == 200 {
			r.Body.Close()
			break
		}
		if time.Now().After(ready) {
			log.Fatal("minio did not come up within a minute")
		}
		time.Sleep(100 * time.Millisecond)
	}
	bucket := store.Bucket{Endpoint: "http://" + addr, Bucket: "owner-bucket", Key: key, Secret: secret, Region: region}
	b := store.S3Blobs{B: bucket, HTTP: http.DefaultClient}

	// A day of originals in the directory, moved to the bucket and each read back by its hash.
	t0 := time.Now()
	dirBlobs := store.DirBlobs{Dir: filepath.Join(dir, "blobs")}
	var day int
	sums := sha256.New()
	for i := 0; i < perDay; i++ {
		raw := message(i)
		day += len(raw)
		sha, err := dirBlobs.Put(ctx, raw)
		must(err)
		sums.Write([]byte(sha))
	}
	n, err := store.MoveToBucket(ctx, dirBlobs, b)
	must(err)
	left, _ := dirBlobs.List()
	hold(n == perDay && len(left) == 0, fmt.Sprintf("moved %d of %d, %d left", n, perDay, len(left)))
	say("moved %d originals (%d bytes, hashes %x) to the bucket, %d left in the directory", n, day, sums.Sum(nil)[:8], len(left))
	fmt.Printf("TIME moved a day of originals in %v\n", time.Since(t0).Round(time.Millisecond))

	// One offline upload at the largest the server takes, written as the server writes it
	// (SwitchBlobs, the bucket in use), read back and asked for.
	t0 = time.Now()
	big := make([]byte, audio.MaxFile)
	rand.NewChaCha8([32]byte{}).Read(big)
	sw := store.NewSwitchBlobs(store.DirBlobs{Dir: filepath.Join(dir, "local")})
	sw.Use(b)
	sha, err := sw.Put(ctx, big)
	must(err)
	back, err := sw.Get(ctx, sha)
	must(err)
	has, err := sw.Has(ctx, sha)
	must(err)
	again, err := b.Put(ctx, big) // a repeat finds it there (HEAD) and writes nothing
	must(err)
	hold(bytes.Equal(back, big) && has && again == sha, "the offline upload did not read back equal, found and not written again")
	say("offline upload of %d bytes: put %s, read back equal %v, has %v, put again %v", len(big), sha[:16], bytes.Equal(back, big), has, again == sha)
	fmt.Printf("TIME the offline upload put and read back in %v\n", time.Since(t0).Round(time.Millisecond))
	back = nil

	// What the bucket answers absent, and what it refuses: another secret, another region.
	absent := hex.EncodeToString(make([]byte, 32))
	has, err = b.Has(ctx, absent)
	_, gerr := b.Get(ctx, absent)
	hold(err == nil && !has && gerr != nil && gerr.Error() == "blobs: not found", "the absent object was found or read")
	say("absent: has %v (%v), get: %v", has, err, gerr)
	wrong := b
	wrong.B.Secret = secret + "x"
	_, err = wrong.Put(ctx, []byte("signed with another secret"))
	hold(err != nil && err.Error() == "bucket PUT answered 403", "another secret was not answered 403")
	say("another secret: %v", err)
	other := b
	other.B.Region = "us-east-1"
	_, err = other.Get(ctx, sha)
	hold(err != nil && err.Error() == "bucket GET answered 400", "another region was not answered 400")
	say("another region: %v", err)

	h := sha256.Sum256([]byte(strings.Join(out, "\n")))
	fmt.Printf("PROBE same %x\n", h[:8])
	if len(failed) > 0 {
		fmt.Printf("PROBE failed: %s\n", strings.Join(failed, "; "))
		cmd.Process.Kill()
		cmd.Wait()
		os.RemoveAll(dir)
		os.Exit(1)
	}
}

// message is the i-th original of a day, two shapes in turn: a plain note, and an invoice
// with its PDF.
func message(i int) []byte {
	head := fmt.Sprintf("Message-ID: <probe-%d@example.com>\r\nTo: owner@example.com\r\n", i)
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

func free() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
