package processor_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sgaunet/mdtohtml/pkg/converter"
	"github.com/sgaunet/mdtohtml/pkg/processor"
)

// The first two files must overlap. Neither can finish by itself.
type pairedConverter struct {
	converter.Converter
	first, second chan struct{}
}

func (c *pairedConverter) Convert(input []byte) ([]byte, error) {
	var other chan struct{}
	switch string(input) {
	case "a.md":
		close(c.first)
		other = c.second
	case "b.md":
		close(c.second)
		other = c.first
	default:
		return input, nil
	}
	select {
	case <-other:
		return input, nil
	case <-time.After(5 * time.Second):
		return nil, errors.New("timed out waiting for the other conversion")
	}
}

func TestConcurrentConversions(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	writeInputs(t, in, "a.md", "b.md", "c.md", "d.md", "e.md")
	c := &pairedConverter{
		Converter: converter.NewCompleteConverter(converter.DefaultOptions()),
		first:     make(chan struct{}),
		second:    make(chan struct{}),
	}
	p := processor.NewFileProcessor(c)
	opts := processor.ProcessOptions{Pattern: "*.md", OutputDir: out, Concurrency: 2}
	if err := p.ProcessDirectory(in, opts); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		data, err := os.ReadFile(filepath.Join(out, name+".html"))
		if err != nil || string(data) != name+".md" {
			t.Errorf("%s: got %q, error %v", name, data, err)
		}
	}
}

func TestConcurrentOutputCollision(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	writeInputs(t, in, "a.md", "b.md", "c.md")
	writeInputs(t, out, "a.html")
	if err := os.Link(filepath.Join(out, "a.html"), filepath.Join(out, "b.html")); err != nil {
		t.Skipf("cannot link outputs: %v", err)
	}
	var progress []int
	opts := processor.ProcessOptions{
		Pattern: "*.md", OutputDir: out, Concurrency: 10,
		OnProgress: func(done, _ int) { progress = append(progress, done) },
	}
	err := newProcessor().ProcessDirectory(in, opts)
	assertCollision(t, err, filepath.Join(in, "a.md"), filepath.Join(in, "b.md"))
	assertContains(t, filepath.Join(out, "b.html"), "<p>a.md</p>")
	if _, err := os.Stat(filepath.Join(out, "c.html")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no output for c.md, got %v", err)
	}
	if !slices.Equal(progress, []int{0, 1}) {
		t.Errorf("unexpected progress: %v", progress)
	}
}

var errBadInput = errors.New("bad input")

// lastFirstConverter finishes a.md only once c.md is rendered, and fails on the
// content "bad".
type lastFirstConverter struct {
	converter.Converter
	last chan struct{}
}

func (c *lastFirstConverter) Convert(input []byte) ([]byte, error) {
	switch string(input) {
	case "a.md":
		select {
		case <-c.last:
		case <-time.After(5 * time.Second):
			return nil, errors.New("timed out waiting for c.md")
		}
	case "c.md":
		close(c.last)
	case "bad":
		return nil, errBadInput
	}
	return input, nil
}

// TestConcurrentFailure checks that a batch stops at the first file that fails,
// in plan order: c.md is rendered before anything is written, but not saved.
func TestConcurrentFailure(t *testing.T) {
	tests := []struct {
		name    string
		breakB  func(t *testing.T, input, output string)
		wantErr error // optional
	}{
		{
			name: "read",
			breakB: func(t *testing.T, input, _ string) {
				t.Helper()
				if err := os.Remove(input); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("missing", input); err != nil {
					t.Skipf("cannot create symbolic links: %v", err)
				}
			},
			wantErr: os.ErrNotExist,
		},
		{
			name: "conversion",
			breakB: func(t *testing.T, input, _ string) {
				t.Helper()
				if err := os.WriteFile(input, []byte("bad"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: errBadInput,
		},
		{
			name: "write",
			breakB: func(t *testing.T, _, output string) {
				t.Helper()
				if err := os.Mkdir(output, 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in, out := t.TempDir(), t.TempDir()
			writeInputs(t, in, "a.md", "b.md", "c.md")
			untouched := filepath.Join(out, "c.html")
			if err := os.WriteFile(untouched, []byte("previous"), 0o600); err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(in, "b.md")
			tt.breakB(t, input, filepath.Join(out, "b.html"))

			var progress []int
			p := processor.NewFileProcessor(&lastFirstConverter{
				Converter: converter.NewCompleteConverter(converter.DefaultOptions()),
				last:      make(chan struct{}),
			})
			err := p.ProcessDirectory(in, processor.ProcessOptions{
				Pattern: "*.md", OutputDir: out, Concurrency: 3,
				OnProgress: func(done, _ int) { progress = append(progress, done) },
			})

			if err == nil || !strings.Contains(err.Error(), "'"+input+"'") {
				t.Errorf("error = %v, want it to name '%s'", err, input)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want wrapping %v", err, tt.wantErr)
			}
			assertContains(t, filepath.Join(out, "a.html"), "a.md")
			assertContains(t, untouched, "previous")
			if !slices.Equal(progress, []int{0, 1}) {
				t.Errorf("progress = %v, want [0 1]", progress)
			}
		})
	}
}
