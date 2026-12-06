package usecase

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// ErrConfirmRequired: destructive action without the exact project name typed.
var ErrConfirmRequired = errors.New("confirmación requerida: escribe el nombre del proyecto")

// ErrBadArg: argument rejected by the GUI guard-rails (A6).
var ErrBadArg = errors.New("argumento rechazado por la validación de la GUI")

// destructive recipes need typed confirmation (the name is the only proof
// of what gets deleted, A7); down included: it tears the slot cluster down.
// S4c P0.1 (ruling C.1-ii): la clasificación es ÚNICA fuente de verdad
// (Classify) y el default para receta NO listada es DESTRUCTIVA (fail-safe:
// el accidente de Servicios — purge/on sin guard — no se re-paga).
var destructive = map[string]bool{"purge": true, "reset-db": true, "down": true}

// ActionClass: las 3 clases visuales/gate del patrón S4c.
type ActionClass int

const (
	ClassRead ActionClass = iota
	ClassMutate
	ClassDestructive
)

var classRead = map[string]bool{"doctor": true, "status": true, "logs": true, "test-registry": true, "gateway-test": true, "contract": true, "check": true, "context": true, "redis-cli": true, "mysql": true, "pubsub": true}
var classMutate = map[string]bool{"up": true, "deploy": true, "new-project": true, "bootstrap-build": true, "scaffold": true, "scaffold-refresh": true, "install": true, "use": true, "dev": true, "build": true, "restart": true}
var classDestructive = map[string]bool{"purge": true, "reset-db": true, "down": true, "off": true, "delete": true, "drain": true, "destroy": true, "stop": true}

// Classify: unknown => destructive (NUNCA default lectura; el mutate sin
// lista podría borrar, el destructive de más solo cuesta un diálogo).
func Classify(name string) ActionClass {
	switch {
	case classDestructive[name]:
		return ClassDestructive
	case classRead[name]:
		return ClassRead
	case classMutate[name]:
		return ClassMutate
	case name == "upgrade-project":
		return ClassMutate // se promueve a destructiva con --apply (NeedsTypedConfirm)
	default:
		return ClassDestructive
	}
}

// NeedsTypedConfirm: true si la receta (con esos args) exige escribir el
// nombre del proyecto ANTES de ejecutar — regla de dominio, no de UI.
// Incluye: upgrade-project --apply y cualquier ClassDestructive.
func NeedsTypedConfirm(name string, args []string) bool {
	if name == "upgrade-project" {
		for _, a := range args {
			if a == "--apply" {
				return true
			}
		}
		return false
	}
	return Classify(name) == ClassDestructive
}

// Destructive reports whether a recipe name requires typed confirmation.
// (S4c: delega a NeedsTypedConfirm sin args; se mantiene por compat.)
func Destructive(name string) bool { return Classify(name) == ClassDestructive }

// argForbidden: shell metasyntax. Even through argv, a quoted string can
// still reach `bash -cu` inside the recipe body via just's expansion. The
// GUI is a keyboard-focused surface; the CLI was never one (A6).
const argForbidden = "'\"`$;|&\n(){}[]*?"

// Actions runs declared recipes through the standard CLI. Never `just use`.
type Actions struct {
	Runner port.Runner
	Probe  port.ContractProbe
	Tree   string // absolute root of the standard
}

// Resolve returns the declared, visible recipe or ErrNotDeclared (hidden).
func (a Actions) Resolve(ctx context.Context, surface, name string) (*domain.Receta, error) {
	c, err := a.Probe.Probe(ctx, a.Tree)
	if err != nil {
		return nil, err
	}
	r := c.Declared(surface, name)
	if r == nil || r.Private {
		return nil, fmt.Errorf("%w: %s/%s", ErrNotDeclared, surface, name)
	}
	return r, nil
}

// ValidateArgs checks arity against the contract and applies the A6
// guard-rails per argument. mysql's q= is the one free-text surface:
// read verbs pass; writes need writeOK (bold confirmation at the UI).
func ValidateArgs(r *domain.Receta, args []string, writeOK bool) error {
	nvar := false
	for _, p := range r.Params {
		if p.Variadic {
			nvar = true
		}
	}
	if !nvar && len(args) > len(r.Params) {
		return fmt.Errorf("%w: %s acepta %d args, llegan %d", ErrBadArg, r.Name, len(r.Params), len(args))
	}
	if len(args) < r.Mandatory() {
		return fmt.Errorf("%w: %s exige %d args", ErrBadArg, r.Name, r.Mandatory())
	}
	for i, arg := range args {
		if len(arg) > 256 {
			return fmt.Errorf("%w: arg %d excesivamente largo", ErrBadArg, i)
		}
		if strings.HasPrefix(arg, "-") {
			if r.Name == "upgrade-project" && i == 1 && (arg == "--check" || arg == "--apply") {
				// enum exacto declarado por el estándar; nada más pasa con -
			} else {
				return fmt.Errorf("%w: arg %d empieza por - (flag-injection; just 1.59 no tiene separador fiable, medido S5)", ErrBadArg, i)
			}
		}
		if (r.Name == "new-project" || r.Name == "upgrade-project") && i == 0 {
			if !ValidProjectName(arg) {
				return fmt.Errorf("%w: nombre de proyecto inválido %q", ErrBadArg, arg)
			}
		}
		if strings.ContainsAny(arg, argForbidden) {
			if r.Name == "mysql" && i == 0 && writeOK {
				continue // SQL legitimately needs () and *; verb checked below
			}
			return fmt.Errorf("%w: arg %d contiene metacaracteres %q", ErrBadArg, i, argForbidden)
		}
		if r.Name == "mysql" && i == 0 {
			w := strings.ToUpper(strings.SplitN(strings.TrimSpace(arg), " ", 2)[0])
			switch w {
			case "SELECT", "SHOW", "DESCRIBE", "EXPLAIN":
			default:
				if !writeOK {
					return fmt.Errorf("%w: mysql solo lectura sin confirmación de escritura (%s)", ErrBadArg, w)
				}
			}
		}
	}
	return nil
}

// Run executes a declared recipe: argv always, LOCALDEV_PROJECT always,
// absolute CWD always. confirm must equal project for destructive ones.
func (a Actions) Run(ctx context.Context, project, surface, name string, args []string, confirm string, writeOK bool) (port.Output, error) {
	r, err := a.Resolve(ctx, surface, name)
	if err != nil {
		return port.Output{}, err
	}
	if NeedsTypedConfirm(name, args) && confirm != project {
		return port.Output{}, ErrConfirmRequired
	}
	if err := ValidateArgs(r, args, writeOK); err != nil {
		return port.Output{}, err
	}
	env := map[string]string{"LOCALDEV_PROJECT": project}
	if err := EnvInvariant(env, project); err != nil {
		return port.Output{}, err
	}
	dir, argv := cmd(a.Tree, project, surface, name, args)
	out, err := a.Runner.Run(ctx, dir, env, argv...)
	out.Stdout, out.Stderr = Clean(out.Stdout), Clean(out.Stderr)
	return out, err
}

// ProjectMeta is the meta dir of one project (measured: the standard scans
// ${LOCALDEV_ROOT:-<tree>/.work}/<name>/meta, bin/lib.sh:75,83).
func ProjectMeta(tree, project string) string {
	return filepath.Join(tree, ".work", project, "meta")
}

// cmd maps (surface, recipe, args) to (cwd, argv). The root surface runs at
// the standard tree; the meta surface inside the project's meta dir.
// Pure, so injection tests assert the literal argv.
func cmd(tree, project, surface, name string, args []string) (string, []string) {
	bin := append([]string{"just", name}, args...)
	if surface == "meta" {
		return ProjectMeta(tree, project), bin
	}
	return tree, bin
}

// ValidProjectName: regex literal del estándar (bin/new-project.sh:5) +
// rechazo explícito de traversal (S5-QA-D3: '/','..','~' antes ni pasaban).
var projNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,20}$`)

func ValidProjectName(s string) bool {
	if !projNameRE.MatchString(s) {
		return false
	}
	return !strings.ContainsAny(s, "/\\~") && !strings.Contains(s, "..")
}

// EnvInvariant asserts the hard rule: LOCALDEV_PROJECT set, never .active.
func EnvInvariant(env map[string]string, project string) error {
	if v, ok := env["LOCALDEV_PROJECT"]; !ok || v != project {
		return fmt.Errorf("%w: env sin LOCALDEV_PROJECT=%s", ErrBadArg, project)
	}
	return nil
}
