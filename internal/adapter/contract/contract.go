// Package contract probes the machine-readable CLI contract.
// Primary source: `just contract` (v0.1.4, schema 1). Fallback:
// `just --dump --dump-format json` when the recipe is missing (older
// standard). Parsing is forward-tolerant: extra JSON fields are ignored.
package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// Probe implements port.ContractProbe over a Runner.
type Probe struct {
	Runner port.Runner

	mu    sync.Mutex
	cache map[string]domain.Contrato // per tree; refresh with Refresh
}

// wire types mirror bin/contract.sh output; unknown fields tolerated.
type wparam struct {
	Name     string  `json:"name"`
	Default  *string `json:"default"`
	Variadic bool    `json:"variadic"`
}
type wreco struct {
	Name         string   `json:"name"`
	Parameters   []wparam `json:"parameters"`
	Dependencies []string `json:"dependencies"`
	Private      bool     `json:"private"`
	Doc          string   `json:"doc"`
}
type wproj struct {
	Name         string `json:"name"`
	Idx          int    `json:"idx"`
	GatewayHTTP  int    `json:"gateway_http"`
	GatewayHTTPS int    `json:"gateway_https"`
	Registry     string `json:"registry"`
	Kubeconfig   string `json:"kubeconfig"`
	Context      string `json:"context"`
}
type wcontract struct {
	Standard      string            `json:"standard"`
	Schema        int               `json:"schema"`
	Tree          string            `json:"tree"`
	ActiveProject string            `json:"active_project"`
	Projects      []wproj           `json:"projects"`
	Tools         map[string]string `json:"tools"`
	Surfaces      struct {
		Root []wreco `json:"root"`
		Meta []wreco `json:"meta"`
	} `json:"surfaces"`
}

func conv(surface string, in []wreco) []domain.Receta {
	out := make([]domain.Receta, 0, len(in))
	for _, r := range in {
		d := domain.Receta{Name: r.Name, Deps: r.Dependencies, Private: r.Private, Doc: r.Doc, Surface: surface}
		for _, p := range r.Parameters {
			d.Params = append(d.Params, domain.Param{Name: p.Name, Default: p.Default, Variadic: p.Variadic})
		}
		out = append(out, d)
	}
	return out
}

func parse(b []byte) (domain.Contrato, error) {
	var w wcontract
	if err := json.Unmarshal(b, &w); err != nil {
		return domain.Contrato{}, fmt.Errorf("contract json: %w", err)
	}
	if w.Standard != "" && w.Standard != "localdev" {
		return domain.Contrato{}, fmt.Errorf("standard inesperado: %q", w.Standard)
	}
	c := domain.Contrato{
		Standard: w.Standard, Schema: w.Schema, Tree: w.Tree,
		ActiveProject: w.ActiveProject, Tools: w.Tools,
		Surfaces: map[string][]domain.Receta{
			"root": conv("root", w.Surfaces.Root),
			"meta": conv("meta", w.Surfaces.Meta),
		},
	}
	for _, p := range w.Projects {
		c.Projects = append(c.Projects, domain.Proyecto{
			Name: p.Name, Idx: p.Idx, GatewayHTTP: p.GatewayHTTP,
			GatewayHTTPS: p.GatewayHTTPS, Registry: p.Registry,
			Kubeconfig: p.Kubeconfig, Context: p.Context,
		})
	}
	return c, nil
}

// dumpRecipe mirrors `just --dump --dump-format json` recipe objects
// (measured v1.59.0: parameters have name/default/variadic; the fallback
// exists ONLY for standards older than v0.1.4; schema drift => tolerant).
type dumpRecipe struct {
	Doc        string `json:"doc"`
	Private    bool   `json:"private"`
	Parameters []struct {
		Name     string  `json:"name"`
		Default  *string `json:"default"`
		Variadic bool    `json:"variadic"`
	} `json:"parameters"`
}

// fallback builds the same domain.Contrato from raw just dumps (root
// justfile + template justfile), used when `just contract` is unknown.
func (p *Probe) fallback(ctx context.Context, tree string) (domain.Contrato, error) {
	load := func(justfile string, surface string) ([]domain.Receta, error) {
		args := []string{"just"}
		if justfile != "" {
			args = append(args, "-f", justfile)
		}
		args = append(args, "--dump", "--dump-format", "json")
		out, err := p.Runner.Run(ctx, tree, map[string]string{"LOCALDEV_PROJECT": ""}, args...)
		if err != nil || out.Rc != 0 {
			return nil, fmt.Errorf("dump %s rc=%d err=%v", surface, out.Rc, err)
		}
		var d struct {
			Recipes map[string]dumpRecipe `json:"recipes"`
		}
		if err := json.Unmarshal([]byte(out.Stdout), &d); err != nil {
			return nil, fmt.Errorf("dump json %s: %w", surface, err)
		}
		rs := make([]domain.Receta, 0, len(d.Recipes))
		for name, r := range d.Recipes {
			rc := domain.Receta{Name: name, Doc: r.Doc, Private: r.Private, Surface: surface}
			for _, q := range r.Parameters {
				rc.Params = append(rc.Params, domain.Param{Name: q.Name, Default: q.Default, Variadic: q.Variadic})
			}
			rs = append(rs, rc)
		}
		return rs, nil
	}
	root, err := load(filepath.Join(tree, "justfile"), "root")
	if err != nil {
		return domain.Contrato{}, err
	}
	meta, err := load(filepath.Join(tree, "template", "justfile"), "meta")
	if err != nil {
		meta = nil // meta surface optional in fallback
	}
	return domain.Contrato{Standard: "localdev", Tree: tree, Surfaces: map[string][]domain.Receta{"root": root, "meta": meta}}, nil
}

// Probe runs `just contract` in the tree (or returns cache).
// Refresh(ctx, tree) forces a re-read (drift checks after upgrades).
func (p *Probe) Probe(ctx context.Context, tree string) (domain.Contrato, error) {
	p.mu.Lock()
	if c, ok := p.cache[tree]; ok && p.cache != nil {
		p.mu.Unlock()
		return c, nil
	}
	p.mu.Unlock()

	out, err := p.Runner.Run(ctx, tree, map[string]string{"LOCALDEV_PROJECT": ""}, "just", "contract")
	var c domain.Contrato
	if err != nil {
		return c, err
	}
	if out.Rc == 0 && len(out.Stdout) > 0 {
		c, err = parse([]byte(out.Stdout))
	} else {
		// receta contract ausente => estandar pre-v0.1.4: fallback a dumps
		c, err = p.fallback(ctx, tree)
	}
	if err != nil {
		return c, err
	}
	p.mu.Lock()
	if p.cache == nil {
		p.cache = map[string]domain.Contrato{}
	}
	p.cache[tree] = c
	p.mu.Unlock()
	return c, nil
}

// Refresh drops the cached contract for a tree before probing again.
func (p *Probe) Refresh(ctx context.Context, tree string) (domain.Contrato, error) {
	p.mu.Lock()
	delete(p.cache, tree)
	p.mu.Unlock()
	return p.Probe(ctx, tree)
}
