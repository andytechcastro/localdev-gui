// Command e2e: harness de evidencia S4 (NO es la app de reparto).
// -mode e2: app Fyne real (GL, DISPLAY) + 4 streams `just logs` contra
//
//	demo-dev + muestreo RSS + detección de corte de stream.
//
// -mode e3: ciclo off->0/0->deploy->1/1->gateway-test sobre UN svc demo,
//
//	exclusivamente vía usecase/ports (los mismos argv que la UI).
//
// Captura PNG del árbol UI vía driver/software (RenderCanvas) en ambos modos.
package main

import (
	"context"
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"localdev-gui/internal/adapter/contract"
	"localdev-gui/internal/adapter/locker"
	"localdev-gui/internal/adapter/stdcli"
	"localdev-gui/internal/ui"
	"localdev-gui/internal/usecase"
)

func vmRSSMiB() float64 {
	b, _ := os.ReadFile("/proc/self/status")
	for _, line := range splitLines(string(b)) {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok { // "VmRSS:\t N kB"
			f := strings.Fields(rest)
			if len(f) > 0 {
				var kb float64
				fmt.Sscanf(f[0], "%f", &kb)
				return kb / 1024
			}
		}
	}
	return -1
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := range len(s) {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}

func deps(tree string) (ui.Deps, *usecase.Streams, *usecase.Services) {
	r := stdcli.Runner{}
	sr := stdcli.StreamRunner{}
	probe := &contract.Probe{Runner: r}
	lk := locker.Locker{Runner: r}
	streams := &usecase.Streams{Runner: sr, Locker: lk}
	sv := &usecase.Services{Runner: r, Locker: lk}
	return ui.Deps{
		Tree:     tree,
		Snapshot: usecase.Snapshot{Runner: r, Probe: probe, Locker: lk},
		Actions:  &usecase.Actions{Runner: r, Probe: probe, Tree: tree},
		Services: *sv,
		Streams:  streams,
		Palette:  usecase.Palette{Probe: probe},
	}, streams, sv
}

func shotPath(rel string) string {
	dir := os.Getenv("GUI_SHOTS")
	if dir == "" {
		dir = "/tmp/opencode/gui-shots" // N2 (S5 regate): sin env, QA veía SHOT_ERR "/dashboard.png"
	}
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, rel)
}

func shot(w fyne.Window, path string) {
	w.Content().Refresh()
	time.Sleep(150 * time.Millisecond)
	img := w.Canvas().Capture()
	f, err := os.Create(path)
	if err != nil {
		fmt.Println("SHOT_ERR", err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Println("SHOT_ERR", err)
		return
	}
	fmt.Println("SHOT_OK", path)
}

func main() {
	mode := flag.String("mode", "e2", "e2|e3")
	tree := flag.String("tree", os.Getenv("HOME")+"/Proyectos/DesarrolloDev/localdev", "raíz del estándar")
	svc := flag.String("svc", "svc-go", "servicio para e3")
	secs := flag.Int("secs", 60, "duración e2")
	flag.Parse()
	ctx := context.Background()

	d, streams, svcs := deps(*tree)

	if *mode == "e3" {
		e3(ctx, *tree, *svc, d, svcs)
		return
	}

	// ---- E2 ----
	a := app.NewWithID("dev.localdev.gui")
	gui := ui.New(a, d)
	gui.LoadProjects()
	gui.Window().Show() // ventana real GL si hay DISPLAY; test-driver lo cubre ui_test
	time.Sleep(1500 * time.Millisecond)
	fmt.Printf("E2 rss_idle=%.1f MiB\n", vmRSSMiB())

	repos := []string{"svc-go", "svc-node", "gateway-frontend", "gateway-grpc-echo"}
	var tails []*usecase.Tail
	for _, repo := range repos {
		t, err := streams.Tail(ctx, *tree, "demo", repo)
		if err != nil {
			fmt.Printf("E2 tail %s ERR %v\n", repo, err)
			continue
		}
		tails = append(tails, t)
		fmt.Printf("E2 tail %s ok\n", repo)
	}

	shot(gui.Window(), shotPath("dashboard.png"))

	start := time.Now()
	closedAt := map[string]time.Time{}
	peak := 0.0
	for time.Since(start) < time.Duration(*secs)*time.Second {
		time.Sleep(time.Second)
		r := vmRSSMiB()
		if r > peak {
			peak = r
		}
		fmt.Printf("E2 t=%ds rss=%.1f MiB\n", int(time.Since(start).Seconds()), r)
		for i, t := range tails {
			if t.Closed() {
				if _, ok := closedAt[repos[i]]; !ok {
					closedAt[repos[i]] = time.Now()
					fmt.Printf("E2 stream %s CERRADO t=%ds (retained=%d total=%d)\n",
						repos[i], int(time.Since(start).Seconds()), t.R.Len(), t.R.Total())
					// Reintentar (política v0.1 manual): se re-abre aquí
					if nt, err := streams.Tail(ctx, *tree, "demo", repos[i]); err == nil {
						tails[i] = nt
						fmt.Printf("E2 retry %s OK t=%ds\n", repos[i], int(time.Since(start).Seconds()))
					}
				}
			}
		}
	}
	total := 0
	for _, t := range tails {
		_, tot := t.Status()
		total += tot
	}
	fmt.Printf("E2 FINAL peak_rss=%.1f MiB lines_total=%d active=%d/%d\n",
		peak, total, len(streams.Active()), usecase.MaxStreams)
	shot(gui.Window(), shotPath("logs.png"))
	for _, repo := range repos {
		_ = streams.Stop(ctx, "demo", repo)
	}
	time.Sleep(500 * time.Millisecond)
	os.Exit(0)
}

// e3: flujo completo read-only + off/deploy de UN svc por el contrato.
func e3(ctx context.Context, tree, svc string, d ui.Deps, svcs *usecase.Services) {
	list, err := svcs.Discover(ctx, tree, "demo")
	if err != nil {
		fmt.Println("E3 discover ERR", err)
		os.Exit(1)
	}
	var target *usecase.Service
	for i := range list {
		if list[i].Repo == svc {
			target = &list[i]
		}
	}
	if target == nil {
		fmt.Println("E3 svc no descubierto", svc)
		os.Exit(1)
	}
	fmt.Printf("E3 acciones declaradas de %s:", svc)
	for _, a := range target.Actions {
		fmt.Printf(" %s", a.Name)
	}
	fmt.Println()

	svcState := func() (exists bool, ready bool) {
		st, err := d.Snapshot.Status(ctx, tree, "demo")
		if err != nil {
			return false, false
		}
		for _, a := range st.Apps {
			if f := strings.Fields(a); len(f) >= 2 && f[0] == "deployment.apps/"+svc {
				seen, want, ok := strings.Cut(f[1], "/")
				return true, ok && seen == want && seen != "0"
			}
		}
		return false, false
	}
	waitFor := func(wantExists, wantReady bool) (bool, bool) {
		deadline := time.Now().Add(150 * time.Second)
		for time.Now().Before(deadline) {
			ex, rd := svcState()
			if ex == wantExists && (!wantExists || rd == wantReady) {
				return ex, rd
			}
			time.Sleep(3 * time.Second)
		}
		return svcState()
	}

	out, err := svcs.RunServiceAction(ctx, tree, "demo", *target, "off", nil, "demo")
	fmt.Printf("E3 just off rc=%d err=%v\n", out.Rc, err)
	ex, rd := waitFor(false, false)
	fmt.Printf("E3 tras off: existe=%v ready=%v (querido: gone)\n", ex, rd)

	out, err = svcs.RunServiceAction(ctx, tree, "demo", *target, "deploy", nil, "")
	fmt.Printf("E3 just deploy rc=%d err=%v (puede tardar)\n", out.Rc, err)
	ex, rd = waitFor(true, true)
	fmt.Printf("E3 tras deploy: existe=%v ready=%v\n", ex, rd)

	res, err := d.Actions.Run(ctx, "demo", "root", "gateway-test", nil, "", false)
	fmt.Printf("E3 gateway-test rc=%d err=%v\n", res.Rc, err)
	fmt.Println("E3 salida gateway-test:", firstLines(res.Stdout+res.Stderr, 6))
}

func hasApp(st usecase.ClusterStatus, svc string) bool {
	for _, a := range st.Apps {
		if contains(a, "deployment.apps/"+svc) {
			return true
		}
	}
	return false
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func firstLines(s string, n int) string {
	out := ""
	c := 0
	for _, l := range splitLines(s) {
		if c >= n {
			break
		}
		out += l + " | "
		c++
	}
	return out
}
