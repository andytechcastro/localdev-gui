// Command probe: herramienta de evidencia S3 — ejecuta el núcleo real
// (stdcli + contract + locker) contra un árbol del estándar. SOLO
// read-only: contract, doctor, status. Nunca up/down/purge.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"localdev-gui/internal/adapter/contract"
	"localdev-gui/internal/adapter/locker"
	"localdev-gui/internal/adapter/stdcli"
	"localdev-gui/internal/usecase"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Println("uso: probe <tree-abs> [proyecto]")
		os.Exit(2)
	}
	tree, project := os.Args[1], "demo"
	if len(os.Args) == 3 {
		project = os.Args[2]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	r := stdcli.Runner{}
	probe := &contract.Probe{Runner: r}
	s := usecase.Snapshot{Runner: r, Probe: probe, Locker: locker.Locker{Runner: r}}
	palette := usecase.Palette{Probe: probe}

	c, err := probe.Probe(ctx, tree)
	if err != nil {
		fmt.Println("PROBE_ERR contract:", err)
		os.Exit(1)
	}
	fmt.Printf("CONTRACT schema=%d standard=%s projects=%d root=%d meta=%d\n",
		c.Schema, c.Standard, len(c.Projects), len(c.Surfaces["root"]), len(c.Surfaces["meta"]))
	entries, err := palette.Build(ctx, tree)
	if err != nil {
		fmt.Println("PROBE_ERR palette:", err)
		os.Exit(1)
	}
	fmt.Printf("PALETTE visible=%d (root+meta, privadas ocultas)\n", len(entries))

	for i, p := range c.Projects {
		if p.Name != project {
			continue
		}
		_ = i
		out, v, warns, err := s.Doctor(ctx, tree, p.Name)
		fmt.Printf("DOCTOR proyecto=%s rc=%d veredicto=%s avisos=%d err=%v\n", p.Name, out.Rc, v, warns, err)
		st, err := r.Run(ctx, tree, map[string]string{"LOCALDEV_PROJECT": p.Name}, "just", "status")
		fmt.Printf("STATUS rc=%d line1=%q\n", st.Rc, firstLine(usecase.Clean(st.Stdout)))
		break
	}
}

func firstLine(s string) string {
	for i := range len(s) {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
