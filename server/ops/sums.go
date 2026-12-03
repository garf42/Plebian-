package ops

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A download install lays down (a speech model, the browser bundle) keeps a sums file
// beside what it laid down, in sha256sum's format: its first line is the download's pinned
// sum and name, each further line a file it laid down, relative to its directory. An
// update keeps what is installed when the release pins the same sum and every file still
// hashes as it did when it was laid down; a missing or changed file, or another pin,
// downloads again (G073).

func fileSum(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeSums records the files laid down under dir from the download name pinned at pin.
// sums maps each file (relative to dir) to its sha256; nil hashes each file now.
func writeSums(dir, file, pin, name string, sums map[string]string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", pin, name)
	paths := make([]string, 0, len(sums))
	for p := range sums {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		s := sums[p]
		if s == "" {
			var err error
			if s, err = fileSum(filepath.Join(dir, p)); err != nil {
				return err
			}
		}
		fmt.Fprintf(&b, "%s  %s\n", s, p)
	}
	tmp := file + ".new"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// treeSums lists every regular file under dir's subdirectories subs, to be hashed.
func treeSums(dir string, subs ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subs {
		err := filepath.Walk(filepath.Join(dir, s), func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if fi.Mode().IsRegular() {
				rel, _ := filepath.Rel(dir, p)
				out[rel] = ""
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// sumsMatch reports whether the sums file names the download pinned at pin and every
// file it lists under dir still hashes as listed.
func sumsMatch(dir, file, pin string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	first, files := true, 0
	for sc.Scan() {
		sum, rel, ok := strings.Cut(sc.Text(), "  ")
		if !ok {
			return false
		}
		if first {
			if sum != pin {
				return false
			}
			first = false
			continue
		}
		p := filepath.Join(dir, filepath.Clean("/"+rel))
		if got, err := fileSum(p); err != nil || got != sum {
			return false
		}
		files++
	}
	return sc.Err() == nil && files > 0
}
