package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cempack/epi/internal/workspace"
)

func TestStrayProjectsKeepsRemotelessNamesApart(t *testing.T) {
	root := t.TempDir()
	for _, mod := range []string{"psu100_unix", "psu100_ex"} {
		if err := os.MkdirAll(filepath.Join(root, "tek1", mod, "my_sudo"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := workspace.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	projects := strayProjects(mods)
	if len(projects) != 2 {
		t.Fatalf("want both same-named projects indexed, got %d", len(projects))
	}
	if strayOwner(projects, "my_sudo.pdf", nil) == nil {
		t.Fatal("expected an owner for my_sudo.pdf")
	}
}
