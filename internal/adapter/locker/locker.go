// Package locker reads the v0.1.4 per-repo dev locks (stale-safe JSON)
// without starting any dev command. Format measured in run.sh:
// <meta>/.rendered/locks/<repo>.lock = {pid,startedBy,command,startedAt,start}
// Alive = pid exists AND `ps -o lstart= -p pid` (space-collapsed) matches
// `start` — a recycled PID cannot block forever (the standard's own rule).
package locker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

type Locker struct {
	Runner port.Runner // for the lstart check (argv ps, never sh)
}

func (l Locker) Read(ctx context.Context, metaDir, repo string) (domain.Lock, error) {
	k := domain.Lock{Repo: repo, Path: filepath.Join(metaDir, ".rendered", "locks", repo+".lock")}
	b, err := os.ReadFile(k.Path)
	if os.IsNotExist(err) {
		return k, nil // absent = free
	}
	if err != nil {
		return k, fmt.Errorf("lock read: %w", err)
	}
	k.Present = true
	// tolerant parse: unknown JSON fields are ignored by design
	var w struct {
		Pid       int    `json:"pid"`
		StartedBy string `json:"startedBy"`
		Command   string `json:"command"`
		StartedAt string `json:"startedAt"`
		Start     string `json:"start"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return k, fmt.Errorf("lock json %s: %w", k.Path, err)
	}
	k.Pid, k.StartedBy, k.Command, k.StartedAt, k.Start = w.Pid, w.StartedBy, w.Command, w.StartedAt, w.Start

	if k.Pid <= 0 || k.Start == "" {
		return k, nil // cannot prove aliveness => treat as stale/free
	}
	out, err := l.Runner.Run(ctx, "/", map[string]string{"LOCALDEV_PROJECT": "lock-check"},
		"ps", "-o", "lstart=", "-p", fmt.Sprint(k.Pid))
	if err != nil || out.Rc != 0 {
		return k, nil // process gone => stale
	}
	cur := strings.Join(strings.Fields(out.Stdout), " ")
	k.Alive = cur == k.Start
	return k, nil
}
