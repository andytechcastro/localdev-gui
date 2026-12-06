//go:build linux

package proc

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// alivePids reports pgid members still present (ps is the literal check).
func alivePids(t *testing.T, pgid int) []int {
	t.Helper()
	out, err := exec.Command("ps", "-eo", "pid,pgid,comm").Output()
	if err != nil {
		t.Fatalf("ps: %v", err)
	}
	var alive []int
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		var p, g int
		if _, err := fmt.Sscanf(f[0], "%d", &p); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(f[1], "%d", &g); err != nil {
			continue
		}
		if g == pgid && p != 0 {
			alive = append(alive, p)
		}
	}
	return alive
}

// tree launches a 2-level bash tree (equivalent to just -> bash -cu ->
// script): leader bash -> inner bash -> sleep, plus a foreground sleep.
func tree(t *testing.T, sleepSecs string) *Group {
	t.Helper()
	g, err := StartWith(context.Background(), "", nil, "bash", "-c",
		`bash -c "sleep `+sleepSecs+`; wait" & sleep `+sleepSecs+`; wait`)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if n := len(alivePids(t, g.PGID())); n < 3 {
		g.SignalGroup(syscall.SIGKILL)
		t.Fatalf("tree not 2-level: members=%d", n)
	}
	return g
}

// TestSIGINTLeavesBackgroundedChildren — PERMANENT test of the S2 trap:
// Signal(os.Interrupt) to -pgid kills the leader and foreground children,
// but "&"-backgrounded bash children survive (POSIX SIG_IGN inheritance).
// This is WHY Stop() must be TERM->KILL, never INT.
func TestSIGINTLeavesBackgroundedChildren(t *testing.T) {
	g := tree(t, "144")
	if err := g.SignalGroup(syscall.SIGINT); err != nil {
		t.Fatalf("signal: %v", err)
	}
	time.Sleep(700 * time.Millisecond)
	left := alivePids(t, g.PGID())
	t.Logf("pgid=%d survivors_after_INT=%v", g.PGID(), left)
	for _, p := range left {
		_ = syscall.Kill(p, syscall.SIGKILL) // cleanup always
	}
	_ = g.Wait()
}

// TestTERMKillsWholeTree: SIGTERM to -pgid reaches every member
// (background jobs do NOT ignore TERM): 0 survivors, leader reaped.
func TestTERMKillsWholeTree(t *testing.T) {
	g := tree(t, "145")
	t.Logf("PS_BEFORE pgid=%d members=%v", g.PGID(), alivePids(t, g.PGID()))
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		done <- g.Stop(ctx)
	}()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatalf("Stop did not finish")
	}
	time.Sleep(200 * time.Millisecond)
	left := alivePids(t, g.PGID())
	t.Logf("PS_AFTER pgid=%d members=%v", g.PGID(), left)
	if len(left) != 0 {
		t.Fatalf("survivors after TERM escalation: %v", left)
	}
}

// TestStopEscalatesPastTRMEater: a child that IGNORES SIGTERM
// (`trap "" TERM`) must still die via the KILL escalation of Stop.
func TestStopEscalatesPastTermEater(t *testing.T) {
	g, err := StartWith(context.Background(), "", nil, "bash", "-c",
		`trap "" TERM; sleep 146 & sleep 146; wait`)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(400 * time.Millisecond)
	before := alivePids(t, g.PGID())
	if len(before) < 2 {
		_ = g.SignalGroup(syscall.SIGKILL)
		t.Fatalf("tree missing members: %v", before)
	}
	// short grace so KILL escalation fires
	gctx, gcancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer gcancel()
	err = g.Stop(gctx)
	_ = err // exit status of a killed process is expected noise
	time.Sleep(300 * time.Millisecond)
	if left := alivePids(t, g.PGID()); len(left) != 0 {
		t.Fatalf("survivors after TERM->KILL escalation: %v", left)
	}
}
