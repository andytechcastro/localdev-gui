// Package ring implements a bounded line buffer for log streaming.
// The cap is the memory defense: unbounded accumulation of kubectl logs
// output is the RSS killer identified in the design audit (A5).
package ring

import "sync"

// Ring is a fixed-capacity ring buffer of log lines. Push never blocks
// and drops the oldest line when full (drop-oldest policy, A5-inv1).
type Ring struct {
	mu    sync.Mutex
	buf   []string
	cap   int
	head  int
	count int
	total int // lines ever pushed (for "mostrando N de M")
}

// New returns a Ring holding at most max lines.
func New(max int) *Ring {
	return &Ring{buf: make([]string, max), cap: max}
}

// Push appends a line, evicting the oldest when full. Never blocks.
func (r *Ring) Push(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf[r.head] = line
	r.head = (r.head + 1) % r.cap
	if r.count < r.cap {
		r.count++
	}
	r.total++
}

// Len returns the number of retained lines (<= cap).
func (r *Ring) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count
}

// Total returns the number of lines ever pushed.
func (r *Ring) Total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

// Tail returns up to n most recent lines, oldest first. This is the
// render window: the widget only ever materialises what is visible.
func (r *Ring) Tail(n int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n > r.count {
		n = r.count
	}
	out := make([]string, n)
	start := (r.head - n + 2*r.cap) % r.cap
	for i := range n {
		out[i] = r.buf[(start+i)%r.cap]
	}
	return out
}
