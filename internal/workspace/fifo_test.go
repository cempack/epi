//go:build unix

package workspace

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO in bootstrap/ must not block the scan.
func TestReadBootstrapSkipsFIFO(t *testing.T) {
	boot := filepath.Join(t.TempDir(), "bootstrap")
	if err := os.MkdirAll(boot, 0o755); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(boot, "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	done := make(chan Bootstrap, 1)
	go func() { done <- readBootstrap(filepath.Dir(boot), false) }()
	select {
	case b := <-done:
		if len(b.Binaries) != 0 {
			t.Fatalf("FIFO reported as a binary: %+v", b)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("readBootstrap blocked on a FIFO")
	}
	if IsELF(fifo) {
		t.Fatal("IsELF(fifo) = true")
	}
}
