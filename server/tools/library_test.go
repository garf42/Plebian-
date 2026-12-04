package tools

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// D31 (n.tools): a skill's folder is opened once, and its SKILL.md and files are read
// relative to it. A listing of library/skills saw the folder c as a directory; a run swaps
// it for a link to another skill's folder before its SKILL.md is opened (runs are served
// at once). The read refuses it rather than listing the other skill a second time under
// c's name. The swap cannot be timed from outside the package without a hook, so this
// test hands the reader the name with the link already in place, the state the swap leaves.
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
