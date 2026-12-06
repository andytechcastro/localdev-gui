package locker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"localdev-gui/internal/adapter/stdcli"
)

// writeLock deposita un lock en el formato v0.1.4 medido (run.sh:47).
func writeLock(t *testing.T, dir, repo string, body string) string {
	t.Helper()
	p := filepath.Join(dir, ".rendered", "locks", repo+".lock")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// realStart es el lstart colapsado del proceso test (vivo por definición).
func realStart(t *testing.T, pid int) string {
	t.Helper()
	out, err := exec.Command("ps", "-o", "lstart=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(out)), " ")
}

func TestAliveExternalLock(t *testing.T) {
	dir := t.TempDir()
	start := realStart(t, os.Getpid())
	writeLock(t, dir, "svc-go", fmt.Sprintf(
		`{"pid":%d,"startedBy":"otro@host","command":"just dev","startedAt":"2026-12-06T10:00:00Z","start":"%s","extra_future":42}`,
		os.Getpid(), start))
	l := Locker{Runner: stdcli.Runner{}}
	k, err := l.Read(context.Background(), dir, "svc-go")
	if err != nil {
		t.Fatal(err)
	}
	if !k.Present || !k.Alive || k.StartedBy != "otro@host" {
		t.Fatalf("want alive externo, got %+v", k)
	}
}

func TestStaleLockRecycledPid(t *testing.T) {
	dir := t.TempDir()
	// pid vivo pero con OTRO start-time (PID reutilizado): stale, no bloquea
	writeLock(t, dir, "svc-node", fmt.Sprintf(
		`{"pid":%d,"startedBy":"x@y","command":"just dev","startedAt":"t","start":"Mon Jan 01 00:00:00 2001"}`,
		os.Getpid()))
	l := Locker{Runner: stdcli.Runner{}}
	k, _ := l.Read(context.Background(), dir, "svc-node")
	if k.Alive {
		t.Fatalf("start mismatch NO debe dar alive: %+v", k)
	}
}

func TestDeadPidAndMissing(t *testing.T) {
	dir := t.TempDir()
	writeLock(t, dir, "svc-x", `{"pid":999999,"start":"Fri Dec 05 00:00:00 2025"}`)
	l := Locker{Runner: stdcli.Runner{}}
	k, _ := l.Read(context.Background(), dir, "svc-x")
	if k.Alive {
		t.Fatal("pid muerto no puede ser alive")
	}
	k2, err := l.Read(context.Background(), dir, "no-existe")
	if err != nil || k2.Present {
		t.Fatalf("lock ausente debe ser libre: %+v %v", k2, err)
	}
}
