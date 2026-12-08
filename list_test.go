package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteListSortsByActivityWithSubjects(t *testing.T) {
	root := t.TempDir()
	mod := filepath.Join(root, "tek1", "psu100_unix")
	for _, d := range []string{"my_sudo/bootstrap", "my_ls", "subjects"} {
		if err := os.MkdirAll(filepath.Join(mod, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"my_sudo.pdf", "my_sudo-bootstrap.pdf"} {
		if err := os.WriteFile(filepath.Join(mod, "subjects", f), []byte("pdf"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(mod, "my_ls"), old, old); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeList(&out, io.Discard, root); err != nil {
		t.Fatal(err)
	}
	var list []listProject
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if len(list) != 2 || list[0].Name != "my_sudo" || list[1].Name != "my_ls" {
		t.Fatalf("order: %+v", list)
	}
	p := list[0]
	if p.Module != "psu100_unix" || p.Tek != "tek1" || p.Bootstrap == "" || !p.InBootstrapPhase {
		t.Fatalf("project: %+v", p)
	}
	if len(p.Subjects) != 2 || p.Subjects[0].Label != "main" || p.Subjects[1].Kind != "bootstrap" {
		t.Fatalf("subjects: %+v", p.Subjects)
	}
	if list[1].Subjects == nil {
		t.Fatal("subjects must be [] not null")
	}
}

func TestWriteListSkipsNonUTF8Paths(t *testing.T) {
	root := t.TempDir()
	mod := filepath.Join(root, "tek1", "psu100_unix")
	bad := "caf\xe9_project" // latin-1 e-acute: not valid UTF-8
	for _, d := range []string{"my_ls", bad} {
		if err := os.MkdirAll(filepath.Join(mod, d), 0o755); err != nil {
			t.Skip("filesystem rejects non-UTF-8 names:", err)
		}
	}
	var out, warn bytes.Buffer
	if err := writeList(&out, &warn, root); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(out.String(), '�') {
		t.Fatalf("U+FFFD leaked into JSON: %s", out.String())
	}
	var list []listProject
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "my_ls" {
		t.Fatalf("list: %+v", list)
	}
	if !strings.Contains(warn.String(), "non-UTF-8") {
		t.Fatalf("expected a warning, got %q", warn.String())
	}
}
