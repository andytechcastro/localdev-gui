package usecase

import (
	"context"
	"strings"

	"localdev-gui/internal/domain"
)

// ClusterStatus is the parsed view of `just status` stdout (v0.1.4 format,
// measured live 2026-12-06). Parsing is by section markers; unknown lines
// are kept raw, never dropped silently (contract-drift tolerance).
type ClusterStatus struct {
	Cluster   string
	Ctx       string
	Gateway   string
	Registry  string
	Nodes     []string
	Deps      []string // pods/services/pvc de deps
	Apps      []string // deployment.apps/...
	AppPods   []string
	GatewayLn []string
	Memory    string
	Unknown   []string
	Hints     []domain.Hint // D5: estados accionables detectados al parsear
	Rc        int
	Raw       string
}

// Status runs `just status` for one project (argv, env duro, sin kubectl).
func (s Snapshot) Status(ctx context.Context, tree, project string) (ClusterStatus, error) {
	out, err := s.Runner.Run(ctx, tree, envFor(project), "just", "status")
	st := ClusterStatus{Rc: out.Rc, Raw: Clean(out.Stdout)}
	if err != nil {
		return st, err
	}
	section := "head"
	for line := range strings.SplitSeq(st.Raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "--- "):
			section = strings.TrimPrefix(trimmed, "--- ")
			continue
		case strings.HasPrefix(trimmed, "cluster="):
			for kv := range strings.SplitSeq(trimmed, " ") {
				k, v, ok := strings.Cut(kv, "=")
				if !ok {
					continue
				}
				switch k {
				case "cluster":
					st.Cluster = v
				case "ctx":
					st.Ctx = v
				}
			}
		case strings.HasPrefix(trimmed, "gateway:"):
			for tok := range strings.SplitSeq(trimmed, " ") {
				if rest, ok := strings.CutPrefix(tok, "http"); ok && st.Gateway == "" {
					_ = rest
					st.Gateway = tok
				}
				if v, ok := strings.CutPrefix(tok, "registry:"); ok {
					st.Registry = v
				} else if strings.HasPrefix(tok, "127.0.0.1:") {
					st.Registry = tok
				}
			}
		case section == "nodos":
			st.Nodes = append(st.Nodes, trimmed)
		case section == "deps":
			st.Deps = append(st.Deps, trimmed)
		case section == "app (servicios afiliados)":
			if strings.HasPrefix(trimmed, "deployment.apps/") {
				st.Apps = append(st.Apps, trimmed)
			} else if strings.HasPrefix(trimmed, "pod/") {
				st.AppPods = append(st.AppPods, trimmed)
			} else {
				st.Unknown = append(st.Unknown, trimmed)
			}
		case section == "gateway":
			st.GatewayLn = append(st.GatewayLn, trimmed)
		case section == "ram del cluster":
			st.Memory += trimmed + " "
		default:
			if !strings.HasPrefix(trimmed, "bin/") { // eco de just
				if strings.Contains(trimmed, "no existe") {
					// D5 (medido en captura): "[status] demo-dev no existe:
					// just up" → la línea es un estado ACCIONABLE, no ruido.
					st.Hints = append(st.Hints, domain.Hint{Text: trimmed, Action: "up"})
				} else {
					st.Unknown = append(st.Unknown, trimmed)
				}
			}
		}
	}
	return st, nil
}

// Ready cuenta deployments "a/b" con a==b>0 (replicas=1 es la norma F14,
// pero el parser no lo asume).
func (st ClusterStatus) Ready() (ready, total int) {
	for _, a := range st.Apps {
		total++
		f := strings.Fields(a)
		if len(f) < 2 {
			continue
		}
		seen, want, ok := strings.Cut(f[1], "/")
		if ok && seen == want && seen != "0" {
			ready++
		}
	}
	return
}
