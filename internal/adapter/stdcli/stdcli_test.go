//go:build linux

package stdcli

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func te() map[string]string { return map[string]string{"LOCALDEV_PROJECT": "t"} }

// TestGuards: sin shell, CWD absoluto, env duro, argv no vacío.
func TestGuards(t *testing.T) {
	r := Runner{}
	if _, err := r.Run(context.Background(), "/tmp", te(), "bash", "-c", "echo x"); err == nil {
		t.Fatal("bash permitido")
	}
	if _, err := r.Run(context.Background(), "relativo", te(), "just", "status"); err == nil {
		t.Fatal("CWD relativo permitido")
	}
	if _, err := r.Run(context.Background(), "/tmp", map[string]string{}, "just", "status"); err == nil {
		t.Fatal("env sin LOCALDEV_PROJECT permitido")
	}
	if _, err := r.Run(context.Background(), "/tmp", te()); err == nil {
		t.Fatal("argv vacío permitido")
	}
}

// TestRunResultNotError: rc!=0 es RESULTADO (semáforo), no fallo de llamada.
func TestRunResultNotError(t *testing.T) {
	out, err := Runner{}.Run(context.Background(), "/tmp", te(), "false")
	if err != nil {
		t.Fatalf("rc!=0 no debe dar err: %v", err)
	}
	if out.Rc != 1 {
		t.Fatalf("rc=%d want 1", out.Rc)
	}
}

// TestCancelKillsProcessGroup: al cancelar el ctx el hijo largo muere en
// <3 s (TERM escalado del grupo; aquí el líder ES el grupo, Setpgid) y no
// queda ningún "sleep 70" en ps. La escalada contra trampas TERM completas
// se prueba en adapter/proc (TestStopEscalatesPastTermEater).
func TestCancelKillsProcessGroup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := Runner{}.Run(ctx, "/tmp", te(), "sleep", "70")
	if err == nil {
		t.Fatal("cancel sin error")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("cancel lento: %s", d)
	}
	time.Sleep(1200 * time.Millisecond)
	o, _ := exec.Command("ps", "-eo", "pid,args").Output()
	for line := range strings.SplitSeq(string(o), "\n") {
		if strings.Contains(line, "sleep 70") {
			t.Fatalf("sleep 70 sobrevivió a la cancelación: %s", line)
		}
	}
}
