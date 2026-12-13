package tools

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// D31 (n.tools): a skill's folder is opened as the directory at its name (openDir), so a
// name that is a link when the read reaches it is refused rather than listing the other
// skill a second time under its name.
func TestSkillFolderLinkNotRead(t *testing.T) {
	skills := filepath.Join(t.TempDir(), "library", "skills")
	os.MkdirAll(filepath.Join(skills, "invoices", "ref"), 0o755)
	os.WriteFile(filepath.Join(skills, "invoices", "SKILL.md"), []byte("---\nname: invoices\ndescription: Read a PDF invoice's total.\n---\n"), 0o644)
	os.WriteFile(filepath.Join(skills, "invoices", "ref", "rates.txt"), []byte("rates"), 0o644)
	if err := os.Symlink("invoices", filepath.Join(skills, "c")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(skills)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := readSkill(root, "invoices")
	want := []string{"library/skills/invoices/SKILL.md", "library/skills/invoices/ref/rates.txt"}
	if err != nil || s.Name != "invoices" || s.Description != "Read a PDF invoice's total." || !slices.Equal(s.Files, want) {
		t.Fatalf("a skill's own folder was not read: %+v %v", s, err)
	}
	if s, err := readSkill(root, "c"); err == nil {
		t.Fatalf("a skill's folder that is a link when its SKILL.md is opened was read: %+v", s)
	}
}

// D31 (n.tools): a skill's folder is opened once, and its SKILL.md and files are read
// relative to it. A run (runs are served at once) swaps the folder c with a link to the
// skill s1 (renameat2 RENAME_EXCHANGE) while the library is read, so a listing that saw c
// as a directory may reach a link by the time SKILL.md is opened. No skill is listed twice,
// and every skill's files are under its own folder. The swap loop is bounded by the 10 s
// the runner's stop tests use.
func TestSkillFolderSwapNotFollowed(t *testing.T) {
	ws := t.TempDir()
	skills := filepath.Join(ws, LibraryDir, "skills")
	for _, n := range []string{"s1", "s2"} {
		os.MkdirAll(filepath.Join(skills, n), 0o755)
		os.WriteFile(filepath.Join(skills, n, "SKILL.md"), []byte("---\nname: "+n+"\ndescription: "+n+".\n---\n"), 0o644)
	}
	os.MkdirAll(filepath.Join(skills, "c"), 0o755)
	os.WriteFile(filepath.Join(skills, "c", "SKILL.md"), []byte("---\ndescription: Swapped.\n---\n"), 0o644)
	if err := os.Symlink("s1", filepath.Join(skills, "l")); err != nil {
		t.Fatal(err)
	}
	d, err := os.Open(skills)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	fd := int(d.Fd())
	if err := unix.Renameat2(fd, "c", fd, "l", unix.RENAME_EXCHANGE); err != nil {
		t.Skipf("renameat2 RENAME_EXCHANGE: %v", err)
	}
	stop := make(chan struct{})
	swapped := make(chan struct{})
	go func() {
		defer close(swapped)
		for {
			select {
			case <-stop:
				return
			default:
				unix.Renameat2(fd, "c", fd, "l", unix.RENAME_EXCHANGE)
			}
		}
	}()
	defer func() { close(stop); <-swapped }()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		seen := map[string]bool{}
		for _, s := range ReadLibrary(ws).Skills {
			if seen[s.Name] {
				t.Fatalf("a skill folder swapped for a link mid-read was followed: %s listed twice: %+v", s.Name, s)
			}
			seen[s.Name] = true
			for _, f := range s.Files {
				if !strings.HasPrefix(f, LibraryDir+"/skills/"+s.Name+"/") {
					t.Fatalf("a skill folder swapped for a link mid-read was followed: %s lists %s", s.Name, f)
				}
			}
		}
	}
}
