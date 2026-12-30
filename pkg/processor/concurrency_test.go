package processor_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
