package cmd

import (
	"fmt"
	"io"
	"os"
)

type batchProgress struct {
	out      io.Writer
	terminal bool
	pending  bool
}

func newBatchProgress(out io.Writer) *batchProgress {
	p := &batchProgress{out: out}
	if f, ok := out.(*os.File); ok {
		info, err := f.Stat()
		p.terminal = err == nil && info.Mode()&os.ModeCharDevice != 0
	}
	return p
}

func (p *batchProgress) update(done, total int) {
	prefix := ""
	if p.pending {
		prefix = "\r"
	}
	_, _ = fmt.Fprintf(p.out, "%sConverting %d/%d", prefix, done, total)
	p.pending = true
	if !p.terminal || done == total {
		p.finish()
	}
}

// finish ends an in-place count before the summary or an error.
func (p *batchProgress) finish() {
	if p.pending {
		_, _ = fmt.Fprintln(p.out)
		p.pending = false
	}
}
