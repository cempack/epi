package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cempack/epi/internal/workspace"
)

// minimalPDF builds a one-page PDF whose text pdftotext can read.
func minimalPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 12 Tf 20 100 Td (%s) Tj ET", text)
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return []byte(b.String())
}

// Remote-less projects sharing a name used to collapse into one map entry
// keyed by {name, ""}; every module's project must stay a candidate.
func TestFindStraysKeepsRemotelessProjectsWithSameName(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	dl := t.TempDir()
	t.Setenv("EPI_DOWNLOADS", dl)
	if err := os.WriteFile(filepath.Join(dl, "my_ls.pdf"), minimalPDF("</ MY_LS />"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("pdftotext", filepath.Join(dl, "my_ls.pdf"), "-").Output(); err != nil || !strings.Contains(string(out), "</") {
		t.Skipf("generated PDF unreadable: %v %q", err, out)
	}
	root := t.TempDir()
	var mods []*workspace.Module
	for _, name := range []string{"psu100_a", "psu200_b"} {
		m := &workspace.Module{Tek: "tek1", Dir: name, Path: filepath.Join(root, "tek1", name)}
		m.Projects = []*workspace.Project{{Name: "my_ls", Path: filepath.Join(m.Path, "my_ls"), Module: m}}
		mods = append(mods, m)
	}
	got := findStrays(mods)
	if len(got) != 1 {
		t.Fatalf("want 1 stray, got %+v", got)
	}
	if !strings.HasPrefix(got[0].dst, mods[0].Path) {
		t.Fatalf("tie must resolve to the first project deterministically, got %s", got[0].dst)
	}
}
