package ring

import (
	"strconv"
	"sync"
	"testing"
)

func TestRingDropOlvdest(t *testing.T) {
	r := New(3)
	for i := range 5 {
		r.Push("l" + strconv.Itoa(i))
	}
	if got := r.Len(); got != 3 {
		t.Fatalf("Len=%d want 3", got)
	}
	if got := r.Total(); got != 5 {
		t.Fatalf("Total=%d want 5", got)
	}
	want := []string{"l2", "l3", "l4"}
	got := r.Tail(10)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Tail=%v want %v", got, want)
		}
	}
}

func TestRingTailWrap(t *testing.T) {
	r := New(4)
	for i := range 10 {
		r.Push(strconv.Itoa(i))
	}
	got := r.Tail(3)
	want := []string{"7", "8", "9"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("Tail=%v want %v", got, want)
	}
}

// TestRingConcurrent proves Push/Tail is race-clean and never blocks the
// producer (A5-inv1: the reader must never stall kubectl).
func TestRingConcurrent(t *testing.T) {
	r := New(1000)
	var wg sync.WaitGroup
	for p := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 5000 {
				r.Push(strconv.Itoa(p*5000 + i))
			}
		}()
	}
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 500 {
				_ = r.Tail(80)
				_ = r.Total()
			}
		}()
	}
	wg.Wait()
	if r.Len() != 1000 {
		t.Fatalf("Len=%d want 1000", r.Len())
	}
	if r.Total() != 20000 {
		t.Fatalf("Total=%d want 20000", r.Total())
	}
}
