package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cempack/epi/internal/workspace"
)

func TestDashboardViewRendersCleanly(t *testing.T) {
	mod := &workspace.Module{Tek: "tek1", Dir: "psu100_unix", Path: "/tmp/tek1/psu100_unix"}
	p := &workspace.Project{
		Name:   "my_sudo",
		Path:   "/tmp/tek1/psu100_unix/my_sudo",
		Module: mod,
		Git:    workspace.Git{IsRepo: true, Branch: "main", LastAuthor: "Elliot", LastMsg: "feat: init"},
		Bootstrap: workspace.Bootstrap{
			HasDir: true,
			Dir:    "/tmp/tek1/psu100_unix/my_sudo/bootstrap",
		},
		Subjects: []workspace.Subject{
			{Name: "my_sudo.pdf", Kind: "", Label: "main"},
			{Name: "my_sudo-bootstrap.pdf", Kind: "bootstrap", Label: "bootstrap"},
			{Name: "my_sudo-kickoff.pdf", Kind: "kickoff", Label: "kickoff"},
		},
	}
	mod.Projects = []*workspace.Project{p}

	m := newDashModel("/tmp", []*workspace.Module{mod})
	m.w, m.h = 110, 32

	out := m.View()
	for _, want := range []string{"my_sudo", "Git", "Bootstrap", "Subjects", "MAIN", "BOOT", "KICKOFF", "all keys"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard view missing %q", want)
		}
	}

	m.picking = pickHelp
	if !strings.Contains(m.View(), "Keyboard Shortcuts") {
		t.Errorf("help overlay missing title")
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		s    string
		n    int
		want string
	}{
		{"my_sudo", -4, ""},
		{"my_sudo", 0, ""},
		{"my_sudo", 1, "…"},
		{"my_sudo", 4, "my_…"},
		{"my_sudo", 7, "my_sudo"},
	}
	for _, c := range cases {
		if got := truncate(c.s, c.n); got != c.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}

// tree makes <root>/tek1/<module>/<project> folders; a trailing "/" keeps
// the path a directory, anything else becomes a small file.
func tree(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, p)
		if strings.HasSuffix(p, "/") {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("pdf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSubjectSourcesAndSamePath(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, "folder/", "a.pdf", "b.pdf", "subjects/my_ls.pdf")
	cases := []struct {
		arg     string
		wantErr string
	}{
		{filepath.Join(dir, "a.pdf"), ""},
		{filepath.Join(dir, "folder"), "not a file"},
		{filepath.Join(dir, "missing.pdf"), "file not found"},
	}
	for _, c := range cases {
		_, err := sourceFile(c.arg)
		if (c.wantErr == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("sourceFile(%q) error = %v, want %q", c.arg, err, c.wantErr)
		}
	}
	filed := filepath.Join(dir, "subjects", "my_ls.pdf")
	t.Chdir(filepath.Join(dir, "subjects"))
	rel, err := sourceFile("my_ls.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !samePath(rel, filed) {
		t.Errorf("samePath(%q, %q) = false: filing a subject onto itself would delete it", rel, filed)
	}
	if samePath(filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf")) {
		t.Errorf("identical content in two files must not count as the same path")
	}
}

func TestEnsureGitignoreLines(t *testing.T) {
	repo := t.TempDir()
	for i, want := range []int{1, 0} {
		added, err := ensureGitignoreLines(repo, []string{"/bootstrap/"})
		if err != nil || added != want {
			t.Fatalf("run %d: added %d, err %v; want %d", i, added, err, want)
		}
	}
	broken := t.TempDir()
	if err := os.Mkdir(filepath.Join(broken, ".gitignore"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureGitignoreLines(broken, []string{"/bootstrap/"}); err == nil {
		t.Fatal("expected an error when .gitignore can't be read or written")
	}
}

func TestPickProjectByPath(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "tek1/psu100_unix/my_ls/", "tek2/psu200_unix/my_ls/")
	mods, err := workspace.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tek1/psu100_unix/my_ls", "tek2/psu200_unix/my_ls"} {
		p, err := pickProject(mods, filepath.Join(root, want), "?")
		if err != nil || p.Path != filepath.Join(root, want) {
			t.Errorf("pickProject(%s) = %v, %v", want, p, err)
		}
	}
}

func TestResolveCd(t *testing.T) {
	root := t.TempDir()
	tree(t, root, "tek1/psu100_unix/my_ls/bootstrap/", "tek1/psu100_unix/my_top/")
	boot := filepath.Join(root, "tek1/psu100_unix/my_ls/bootstrap")
	cases := []struct {
		cwd, query, want, wantErr string
	}{
		{t.TempDir(), "", root, ""},
		{t.TempDir(), "/b", "", "not inside a project"},
		{filepath.Join(root, "tek1/psu100_unix/my_ls"), "/b", boot, ""},
		{filepath.Join(root, "tek1/psu100_unix/my_top"), "/b", "", "no bootstrap/"},
		{t.TempDir(), "my_ls/b", boot, ""},
	}
	for _, c := range cases {
		t.Chdir(c.cwd)
		got, err := ResolveCd(root, c.query)
		if got != c.want || (c.wantErr == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("ResolveCd(%q) in %s = %q, %v; want %q, %q", c.query, c.cwd, got, err, c.want, c.wantErr)
		}
	}
}

func TestRunDoctorMissingRoot(t *testing.T) {
	if err := RunDoctor(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("doctor on a missing root must fail, not report a spotless tree")
	}
}
