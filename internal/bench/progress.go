package bench

import (
	"fmt"
	"io"
	"time"
)

const progressInterval = 5 * time.Second

// runProgress is updated synchronously by the operation being measured.
type runProgress struct {
	output       io.Writer
	phase        string
	started      time.Time
	lastLog      time.Time
	files        int64
	bytes        int64
	current      string
	currentBytes int64
}

func newRunProgress(output io.Writer, phase string) *runProgress {
	return &runProgress{output: output, phase: phase, started: time.Now()}
}

func (p *runProgress) beginFile(name string) {
	p.current = name
	p.currentBytes = 0
	p.print(false)
}

func (p *runProgress) update(size int64) {
	p.currentBytes = size
	p.print(false)
}

func (p *runProgress) completeFile(size int64) {
	p.files++
	p.bytes += size
	p.current = ""
	p.currentBytes = 0
	p.print(false)
}

func (p *runProgress) print(force bool) {
	now := time.Now()
	if !force && now.Sub(p.lastLog) < progressInterval {
		return
	}
	p.lastLog = now
	size := p.bytes + p.currentBytes
	fmt.Fprintf(p.output,
		"%s progress: %d files completed, %d bytes (%.2f MiB), elapsed %.1fs, current=%q (%d bytes)\n",
		p.phase, p.files, size, float64(size)/1048576, now.Sub(p.started).Seconds(),
		p.current, p.currentBytes,
	)
}

// progressWriter preserves partial-write counts and the underlying write error.
type progressWriter struct {
	writer   io.Writer
	progress *runProgress
	written  int64
}

func (w *progressWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.written += int64(n)
	w.progress.update(w.written)
	return n, err
}
