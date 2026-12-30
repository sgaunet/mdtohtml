//go:build unix

package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// feedFIFO writes content to the named pipe at path as soon as it is being
// read. It gives up after a few seconds.
func feedFIFO(path, content string) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		// Without O_NONBLOCK, this would wait for a reader forever.
		f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_, err = f.WriteString(content)
			return errors.Join(err, f.Close())
		}
		if !errors.Is(err, syscall.ENXIO) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

// TestBatchConcurrencyFlag checks that --concurrency reaches the processor. The
// results are the same without it, so this uses named pipes: a.md has no
// content until b.md is read, which only happens if both are read at once.
func TestBatchConcurrencyFlag(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	first, second := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	for _, path := range []string{first, second} {
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Skipf("cannot create named pipes: %v", err)
		}
	}

	fed := make(chan struct{})
	go func() {
		defer close(fed)
		err := feedFIFO(second, "# b\n")
		if err != nil {
			t.Errorf("b.md is not read while a.md is: %v", err)
		}
		if err := feedFIFO(first, "# a\n"); err != nil {
			t.Errorf("feeding a.md: %v", err)
		}
		if err != nil {
			// Let the command end.
			_ = feedFIFO(second, "# b\n")
		}
	}()
	err := runCommand(t, "batch", dir, "-o", out, "--concurrency", "2", "--quiet")
	<-fed
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if html := readFile(t, filepath.Join(out, name+".html")); !strings.Contains(html, "<title>"+name+"</title>") {
			t.Errorf("unexpected content for %s", name)
		}
	}
}
