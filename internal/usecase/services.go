package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// Service v0.1 policy: `dev` queda FUERA (consola gestionada/PTY = v0.2);
// deploy/off/status/logs son accionables por repo. Acciones = SOLO recetas
// declaradas y no privadas del dump del justfile del repo (derivación, como
// la palette del estándar; nada hardcodeado por nombre de repo).
var hiddenServiceRecipes = map[string]bool{"dev": true, "_env": true}

// Service es un repo afiliado con sus acciones y lock actual.
type Service struct {
	Repo    string
	Path    string // absoluto
	Actions []domain.Receta
	Lock    domain.Lock // Present+Alive => EXTERNO NO TOCAR; Present+!Alive => reciclado
}

// Services descubre repos bajo <tree>/.work/<project>/*/justfile.
type Services struct {
	Runner port.Runner
	Locker port.Locker
}

type dumpFile struct {
	Recipes map[string]struct {
		Doc     string `json:"doc"`
		Private bool   `json:"private"`
		Params  []struct {
			Name     string  `json:"name"`
			Default  *string `json:"default"`
			Variadic bool    `json:"variadic"`
		} `json:"parameters"`
	} `json:"recipes"`
}

func (sv Services) Discover(ctx context.Context, tree, project string) ([]Service, error) {
	base := filepath.Join(ProjectMeta(tree, project), "..") // .work/<proj>/
	ents, err := os.ReadDir(base)
	if err != nil {
		return nil, fmt.Errorf("descubrimiento %s: %w", base, err)
	}
	var out []Service
	for _, e := range ents {
		if !e.IsDir() || e.Name() == "meta" {
			continue
		}
		repo := filepath.Join(base, e.Name())
		jf := filepath.Join(repo, "justfile")
		if _, err := os.Stat(jf); err != nil {
			continue // sin justfile no es servicio afiliado
		}
		s := Service{Repo: e.Name(), Path: repo}
		res, err := sv.Runner.Run(ctx, repo, map[string]string{"LOCALDEV_PROJECT": project},
			"just", "-f", jf, "--dump", "--dump-format", "json")
		if err != nil {
			return nil, err
		}
		if res.Rc != 0 {
			continue // dump ilegible: repo ignorado, sin pánico (degradación)
		}
		var d dumpFile
		if err := json.Unmarshal([]byte(res.Stdout), &d); err != nil {
			continue
		}
		for name, r := range d.Recipes {
			if r.Private || hiddenServiceRecipes[name] {
				continue
			}
			rc := domain.Receta{Name: name, Doc: r.Doc, Surface: "svc:" + s.Repo}
			for _, p := range r.Params {
				rc.Params = append(rc.Params, domain.Param{Name: p.Name, Default: p.Default, Variadic: p.Variadic})
			}
			s.Actions = append(s.Actions, rc)
		}
		sort.Slice(s.Actions, func(i, j int) bool { return s.Actions[i].Name < s.Actions[j].Name })
		if sv.Locker != nil {
			l, err := sv.Locker.Read(ctx, ProjectMeta(tree, project), s.Repo)
			if err != nil {
				return nil, errors.Join(err)
			}
			s.Lock = l
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out, nil
}

// RunServiceAction ejecuta una accion DECLARADA del repo (argv; CWD repo;
// LOCALDEV_PROJECT siempre). off es "de negocio" (limpia release); nunca
// se senala al proceso de un dev externo (badge lo impide en la UI).
func (sv Services) RunServiceAction(ctx context.Context, tree, project string, svc Service, action string, args []string, confirm string) (port.Output, error) {
	found := false
	for _, a := range svc.Actions {
		if a.Name == action {
			found = true
			if len(args) > len(a.Params) {
				return port.Output{}, fmt.Errorf("%w: %s/%s recibe %d args", ErrBadArg, svc.Repo, action, len(a.Params))
			}
		}
	}
	if !found {
		return port.Output{}, fmt.Errorf("%w: %s/%s no declarada", ErrNotDeclared, svc.Repo, action)
	}
	// S4c P0.1 (C.1-i): el guard de confirmación es DOMINIO, no UI. La ruta
	// por-servicio estaba abierta (accidente demo-dev): destructivo (o
	// desconocido, por C.1-ii) exige confirm == nombre de proyecto.
	if NeedsTypedConfirm(action, args) && confirm != project {
		return port.Output{}, ErrConfirmRequired
	}
	for _, arg := range args {
		if strings.ContainsAny(arg, argForbidden) || strings.HasPrefix(arg, "-") || len(arg) > 256 {
			return port.Output{}, fmt.Errorf("%w: arg %q", ErrBadArg, arg)
		}
	}
	argv := append([]string{"just", "-f", filepath.Join(svc.Path, "justfile"), action}, args...)
	res, err := sv.Runner.Run(ctx, svc.Path, map[string]string{"LOCALDEV_PROJECT": project}, argv...)
	res.Stdout, res.Stderr = Clean(res.Stdout), Clean(res.Stderr)
	return res, err
}
