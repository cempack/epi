package main

import (
	"strings"
	"testing"
)

func TestEditorCommand(t *testing.T) {
	cases := []struct {
		env, bin, args string
	}{
		{"", "nvim", ""},
		{"   ", "nvim", ""},
		{"vim", "vim", ""},
		{"code --wait", "code", "--wait"},
		{"nvim  -p -u NONE", "nvim", "-p -u NONE"},
	}
	for _, c := range cases {
		bin, args := editorCommand(c.env)
		if bin != c.bin || strings.Join(args, " ") != c.args {
			t.Errorf("editorCommand(%q) = %q %q, want %q %q", c.env, bin, args, c.bin, c.args)
		}
	}
}
