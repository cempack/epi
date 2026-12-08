package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanSortsSubjectsAndDetectsBootstrap(t *testing.T) {
	root := t.TempDir()
	mod := filepath.Join(root, "tek1", "psu100_unix")
	proj := filepath.Join(mod, "my_sudo")
	boot := filepath.Join(proj, "bootstrap")
	subj := filepath.Join(mod, "subjects")
	for _, d := range []string{boot, subj} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"my_sudo-kickoff.pdf", "my_sudo-bootstrap.pdf", "my_sudo.pdf"} {
		if err := os.WriteFile(filepath.Join(subj, f), []byte("pdf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Put a fake ELF binary inside bootstrap/.
	bin := filepath.Join(boot, "bootstrap")
	if err := os.WriteFile(bin, []byte{0x7f, 'E', 'L', 'F', 0, 0}, 0o755); err != nil {
		t.Fatal(err)
	}

	mods, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || len(mods[0].Projects) != 1 {
		t.Fatalf("unexpected mods: %+v", mods)
	}
	p := mods[0].Projects[0]
	if len(p.Subjects) != 3 {
		t.Fatalf("expected 3 subjects, got %d", len(p.Subjects))
	}
	if p.Subjects[0].Kind != "" || p.Subjects[1].Kind != "bootstrap" || p.Subjects[2].Kind != "kickoff" {
		t.Fatalf("bad subject order: %+v", p.Subjects)
	}
	if !p.Bootstrap.HasDir || len(p.Bootstrap.Binaries) != 1 {
		t.Fatalf("expected bootstrap dir with 1 binary, got %+v", p.Bootstrap)
	}
	if !p.InBootstrapPhase() {
		t.Fatalf("expected project without Makefile/src to be in bootstrap phase")
	}
	if hits := FindProjects(mods, "sudo"); len(hits) != 1 || hits[0].Name != "my_sudo" {
		t.Fatalf("FindProjects failed: %+v", hits)
	}
}

func TestScanAttachesSubjectsToLongestProjectName(t *testing.T) {
	root := t.TempDir()
	mod := filepath.Join(root, "tek1", "psu100_unix")
	subj := filepath.Join(mod, "subjects")
	for _, d := range []string{filepath.Join(mod, "foo"), filepath.Join(mod, "foo-bar"), subj} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"foo.pdf", "foo-kickoff.pdf", "foo-bar.pdf", "foo-bar-bootstrap.pdf"} {
		if err := os.WriteFile(filepath.Join(subj, f), []byte("pdf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, p := range mods[0].Projects {
		for _, s := range p.Subjects {
			got[p.Name] = append(got[p.Name], s.Name+"="+s.Label)
		}
	}
	want := map[string][]string{
		"foo":     {"foo.pdf=main", "foo-kickoff.pdf=kickoff"},
		"foo-bar": {"foo-bar.pdf=main", "foo-bar-bootstrap.pdf=bootstrap"},
	}
	for name, w := range want {
		if strings.Join(got[name], ",") != strings.Join(w, ",") {
			t.Errorf("%s subjects = %v, want %v", name, got[name], w)
		}
	}
}

// gitRepo makes a repository with n commits, isolated from the user's config.
func gitRepo(t *testing.T, dir string, n int) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")
	run(t, dir, "init", "-q", "-b", "main")
	for i := 0; i < n; i++ {
		run(t, dir, "commit", "-q", "--allow-empty", "-m", "c")
	}
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestReadGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cases := []struct {
		name      string
		setup     func(t *testing.T, dir string)
		ahead     int
		clean     bool
		wantError bool
	}{
		{"no remote", func(t *testing.T, dir string) { gitRepo(t, dir, 2) }, 0, true, false},
		{"remote but no upstream", func(t *testing.T, dir string) {
			gitRepo(t, dir, 3)
			run(t, dir, "remote", "add", "origin", filepath.Join(t.TempDir(), "nowhere.git"))
		}, 3, false, false},
		{"upstream", func(t *testing.T, dir string) {
			bare := filepath.Join(t.TempDir(), "origin.git")
			run(t, t.TempDir(), "init", "-q", "--bare", bare)
			gitRepo(t, dir, 1)
			run(t, dir, "remote", "add", "origin", bare)
			run(t, dir, "push", "-q", "-u", "origin", "main")
			run(t, dir, "commit", "-q", "--allow-empty", "-m", "c")
		}, 1, false, false},
		{"pushed new branch", func(t *testing.T, dir string) {
			bare := filepath.Join(t.TempDir(), "origin.git")
			run(t, t.TempDir(), "init", "-q", "--bare", bare)
			gitRepo(t, dir, 1)
			run(t, dir, "remote", "add", "origin", bare)
			run(t, dir, "push", "-q", "origin", "main")
			run(t, dir, "switch", "-q", "-c", "feature")
		}, 0, true, false},
		{"unreadable repo", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /nonexistent\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, 0, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			c.setup(t, dir)
			g := ReadGit(dir)
			if !g.IsRepo || g.Ahead != c.ahead || g.Clean() != c.clean || (g.Err != "") != c.wantError {
				t.Fatalf("ReadGit = %+v, want ahead=%d clean=%v err=%v", g, c.ahead, c.clean, c.wantError)
			}
		})
	}
}

func TestScanFollowsSymlinkedProjects(t *testing.T) {
	root := t.TempDir()
	mod := filepath.Join(root, "tek1", "psu100_unix")
	outside := filepath.Join(t.TempDir(), "elsewhere_proj")
	for _, d := range []string{filepath.Join(mod, "real_proj"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(mod, "plain.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"linked_proj": outside,
		"self_loop":   mod,  // the module itself: refused
		"root_loop":   root, // an ancestor of the module: refused
		"file_link":   file, // not a directory: refused
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(mod, name)); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range mods[0].Projects {
		names = append(names, p.Name)
	}
	got := strings.Join(names, ",")
	if got != "linked_proj,real_proj" {
		t.Fatalf("projects = %q, want linked_proj,real_proj", got)
	}
}
