package ops_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"plebian/server/ops"
)

// TestSpeechFileReadableByServer: install runs as root and the server's account loads
// the models, so a fetched single-file model is readable by others.
func TestSpeechFileReadableByServer(t *testing.T) {
	from, dst := t.TempDir(), t.TempDir()
	body := []byte("not a real model")
	os.WriteFile(filepath.Join(from, "m.onnx"), body, 0o644)
	sum := sha256.Sum256(body)
	if err := ops.FetchFile(ops.SpeechFile{Name: "m.onnx", SHA256: hex.EncodeToString(sum[:])}, from, dst); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dst, "m.onnx"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o004 == 0 {
		t.Fatalf("the fetched model is %v: the server's account cannot read it", fi.Mode().Perm())
	}
}

func sumOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// D17, D18 (n.ops), G073: an update keeps the speech models installed as their pins laid
// them down and reads nothing for them; a model file missing or changed since, or a new
// pin, is laid down again from its download.
func TestSpeechKeptByPins(t *testing.T) {
	tarball, err := os.ReadFile("testdata/model.tar.bz2")
	if err != nil {
		t.Fatal(err)
	}
	from, dst := t.TempDir(), t.TempDir()
	vad := []byte("a voice detector")
	os.WriteFile(filepath.Join(from, "vad.onnx"), vad, 0o644)
	os.WriteFile(filepath.Join(from, "model.tar.bz2"), tarball, 0o644)
	files := []ops.SpeechFile{{Name: "model.tar.bz2", SHA256: sumOf(tarball), Tar: true}, {Name: "vad.onnx", SHA256: sumOf(vad)}}
	if kept, err := ops.FetchSpeechFiles(dst, from, files); err != nil || kept != 0 {
		t.Fatalf("first install: kept %d, %v", kept, err)
	}
	// The release's downloads are out of reach: what is installed matches, so none is read.
	if kept, err := ops.FetchSpeechFiles(dst, t.TempDir(), files); err != nil || kept != 2 {
		t.Fatalf("an update over models as their pins laid them down: kept %d, %v", kept, err)
	}
	// A file one download laid down is changed, another's is gone: both are laid down again.
	os.WriteFile(filepath.Join(dst, "model", "tokens.txt"), []byte("a\n"), 0o644)
	os.Remove(filepath.Join(dst, "vad.onnx"))
	if kept, err := ops.FetchSpeechFiles(dst, from, files); err != nil || kept != 0 {
		t.Fatalf("an update over a changed and a missing model file: kept %d, %v", kept, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "model", "tokens.txt")); string(b) != "a\nb\nc\n" {
		t.Fatalf("the changed model file after the update: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "vad.onnx")); string(b) != string(vad) {
		t.Fatalf("the missing model file after the update: %q", b)
	}
	// A release pinning another download of the same name lays it down.
	vad2 := []byte("a better voice detector")
	os.WriteFile(filepath.Join(from, "vad.onnx"), vad2, 0o644)
	files[1].SHA256 = sumOf(vad2)
	if kept, err := ops.FetchSpeechFiles(dst, from, files); err != nil || kept != 1 {
		t.Fatalf("an update pinning a new model: kept %d, %v", kept, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "vad.onnx")); string(b) != string(vad2) {
		t.Fatalf("the newly pinned model after the update: %q", b)
	}
}
