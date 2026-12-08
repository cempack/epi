package scaffold

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBootstrapWritesTheSkeletonAndKeepsExistingFiles(t *testing.T) {
	proj := t.TempDir()
	notes := filepath.Join(proj, Dir, "notes.txt")
	if err := os.MkdirAll(filepath.Dir(notes), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	written, err := Bootstrap(proj)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"bootstrap/.gitignore", "bootstrap/Makefile", "bootstrap/include/bootstrap.h", "bootstrap/src/main.c"}
	if !reflect.DeepEqual(written, want) {
		t.Fatalf("written = %v, want %v", written, want)
	}
	if b, _ := os.ReadFile(notes); string(b) != "mine\n" {
		t.Fatalf("notes.txt changed: %q", b)
	}
	makefile, _ := os.ReadFile(filepath.Join(proj, Dir, "Makefile"))
	for _, line := range []string{"NAME = bootstrap\n", "CFLAGS = -g3\n", "LDLIBS =\n", ".PHONY: all clean fclean re\n"} {
		if !strings.Contains(string(makefile), line) {
			t.Errorf("Makefile lacks %q", line)
		}
	}
	if strings.Contains(string(makefile), "unit_tests") {
		t.Error("a bootstrap has no tests")
	}
	if !IsSetUp(proj) {
		t.Error("IsSetUp after Bootstrap")
	}

	// Once set up, nothing is rewritten.
	main := filepath.Join(proj, Dir, "src", "main.c")
	if err := os.WriteFile(main, []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if written, err := Bootstrap(proj); err != nil || written != nil {
		t.Fatalf("second Bootstrap = %v, %v", written, err)
	}
	if b, _ := os.ReadFile(main); string(b) != "work\n" {
		t.Fatalf("main.c rewritten: %q", b)
	}
}

// The skeleton matches what epitech.nvim's bootstrap_templates() writes, when
// a checkout of it sits next to this one (~/Projects/epitech.nvim) and nvim
// is installed. CI has neither and skips it.
func TestBootstrapMatchesEpitechNvim(t *testing.T) {
	plugin, _ := filepath.Abs(filepath.Join("..", "..", "..", "epitech.nvim"))
	if _, err := os.Stat(filepath.Join(plugin, "lua", "epitech", "scaffold.lua")); err != nil {
		t.Skip("no epitech.nvim checkout next to epi")
	}
	if _, err := exec.LookPath("nvim"); err != nil {
		t.Skip("no nvim")
	}
	script := `package.path = "` + plugin + `/lua/?.lua;" .. package.path
vim.opt.runtimepath:prepend("` + plugin + `")
require("epitech").setup()
local scaffold = require("epitech.scaffold")
if not scaffold.bootstrap_templates then io.stdout:write("null") return end
local out = {}
for path, lines in pairs(scaffold.bootstrap_templates()) do out[path] = table.concat(lines, "\n") .. "\n" end
io.stdout:write(vim.json.encode(out))`
	cmd := exec.Command("nvim", "--clean", "--headless", "-u", "NONE", "-l", "-")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "XDG_DATA_HOME="+t.TempDir())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("nvim: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got == nil {
		t.Skip("this epitech.nvim has no bootstrap_templates")
	}
	if want := BootstrapFiles(time.Now().Year()); !reflect.DeepEqual(got, want) {
		t.Fatalf("epitech.nvim writes\n%v\nepi writes\n%v", got, want)
	}
}
