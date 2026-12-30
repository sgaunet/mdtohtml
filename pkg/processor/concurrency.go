package processor

import (
	"fmt"
	"os"
	"sync"

	"github.com/sgaunet/mdtohtml/pkg/converter"
)

// PDF needs the input path to resolve relative image paths, and to report the
// images that are missing.
type inputConverter interface {
	ConvertInput(input []byte, inputPath string) ([]byte, error)
}

type renderedFile struct {
	data []byte
	err  error
}

func (p *FileProcessor) render(path string) renderedFile {
	input, err := os.ReadFile(path)
	if err != nil {
		return renderedFile{err: fmt.Errorf("reading file '%s': %w", path, err)}
	}
	var data []byte
	if c, ok := p.converter.(inputConverter); ok {
		data, err = c.ConvertInput(input, path)
	} else {
		data, err = p.converter.Convert(input)
	}
	return renderedFile{data: data, err: err}
}

// Only the next n files are in flight. Each has a buffered result slot so
// workers can finish even if an earlier file fails or two outputs collide.
type renderPool struct {
	jobs    chan int
	results []chan renderedFile
	workers sync.WaitGroup
	next    int
	total   int
}

func (p *FileProcessor) startRenderPool(plan []FileInfo, n int) *renderPool {
	n = min(n, len(plan))
	pool := &renderPool{
		jobs:    make(chan int, n),
		results: make([]chan renderedFile, n),
		total:   len(plan),
	}
	for i := range n {
		pool.results[i] = make(chan renderedFile, 1)
		pool.jobs <- i
	}
	for range n {
		pool.workers.Go(func() {
			for i := range pool.jobs {
				pool.results[i%n] <- p.render(plan[i].InputPath)
			}
		})
	}
	return pool
}

func (pool *renderPool) close() {
	close(pool.jobs)
	pool.workers.Wait()
}

// The caller checks output aliases and reports progress in this same order.
func (pool *renderPool) writeNext(input, output string) error {
	if err := converter.CheckOutputPath(input, output); err != nil {
		return fmt.Errorf("checking output: %w", err)
	}
	n := len(pool.results)
	result := <-pool.results[pool.next%n]
	if result.err != nil {
		return result.err
	}
	const mode = 0o644
	if err := os.WriteFile(output, result.data, mode); err != nil {
		return fmt.Errorf("writing file '%s': %w", output, err)
	}
	if i := pool.next + n; i < pool.total {
		pool.jobs <- i
	}
	pool.next++
	return nil
}
