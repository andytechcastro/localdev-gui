//go:build linux

package proc

import (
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

// tree launches a 2-level bash tree: leader bash -> inner bash -> sleep,
// plus a foreground sleep. Background (&) jobs inherit SIG_IGN for INT/QUIT.
func tree(t *testing.T) *Group {
	t.Helper()
	g, err := Start("bash", "-c", `bash -c "sleep 124; wait" & sleep 124; wait`)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(500 * time.Millisecond) // let the tree fork
	if n := len(alivePids(t, g.PGID())); n < 3 {
		g.SignalGroup(syscall.SIGTERM)
		t.Fatalf("tree not 2-level: members=%d", n)
	}
	return g
}

// TestSIGINTLeavesBackgroundedChildren documents the measured trap:
// Signal(os.Interrupt) to -pgid kills the leader and foreground children,
// but bash children started with "&" survive because POSIX puts background
// jobs in SIG_IGN for SIGINT/SIGQUIT (inherited across exec).
// Consequence for the app: group-INT alone does NOT guarantee tree death.
func TestSIGINTLeavesBackgroundedChildren(t *testing.T) {
	g := tree(t)
	before := alivePids(t, g.PGID())

	if err := g.SignalGroup(syscall.SIGINT); err != nil {
		t.Fatalf("signal: %v", err)
	}
	time.Sleep(700 * time.Millisecond)
	left := alivePids(t, g.PGID())
	t.Logf("pgid=%d members_before=%v survivors_after_INT=%v", g.PGID(), before, left)
	if len(left) == 0 {
		t.Skip("on this system INT killed everything; trap not reproduced")
	}
	// cleanup
	for _, p := range left {
		_ = syscall.Kill(p, syscall.SIGKILL)
	}
	_ = g.Wait()
}

// TestTERMKillsWholeTree is the escalation path that must ship in v0.1:
// SIGTERM to -pgid reaches every member (background jobs do NOT ignore TERM).
func TestTERMKillsWholeTree(t *testing.T) {
	g := tree(t)

	if err := g.SignalGroup(syscall.SIGTERM); err != nil {
		t.Fatalf("signal: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- g.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("group not reaped within 3s")
	}
	time.Sleep(200 * time.Millisecond)
	if left := alivePids(t, g.PGID()); len(left) != 0 {
		t.Fatalf("survivors in pgid %d after TERM: %v", g.PGID(), left)
	}
}
