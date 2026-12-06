// Package domain holds the pure model of the localdev CLI contract.
// Zero external imports, zero shell strings (S3 hard rule).
package domain

// Verdict is the traffic-light state derived from exit codes only —
// never from ANSI color parsing (A8: level=error with rc=0 exists).
type Verdict int

const (
	NoData Verdict = iota
	OK
	Warn
	Fail
)

func (v Verdict) String() string {
	switch v {
	case OK:
		return "OK"
	case Warn:
		return "AVISO"
	case Fail:
		return "FALLO"
	default:
		return "SIN_DATOS"
	}
}

// Param is one declared recipe parameter from `just contract`.
type Param struct {
	Name     string
	Default  *string // null default = mandatory
	Variadic bool
}

// Receta is one declared recipe of a surface.
type Receta struct {
	Name    string
	Params  []Param
	Deps    []string
	Private bool
	Doc     string
	Surface string // "root" | "meta"
}

// Mandatory reports whether position i (0-based) must be supplied by the user.
func (r Receta) Mandatory() int {
	n := 0
	for _, p := range r.Params {
		if p.Default == nil && !p.Variadic {
			n++
		}
	}
	return n
}

// Proyecto is one slot instance of the standard.
type Proyecto struct {
	Name         string
	Idx          int
	GatewayHTTP  int
	GatewayHTTPS int
	Registry     string
	Kubeconfig   string
	Context      string
}

// Contrato is the machine-readable CLI surface (schema v1).
// Extra JSON fields are ignored on purpose: forward-tolerant probe.
type Contrato struct {
	Standard      string
	Schema        int
	Tree          string
	ActiveProject string
	Projects      []Proyecto
	Tools         map[string]string
	Warnings      []string // avisos del probe (p.ej. palette desde dumps en estándares viejos): visibles, nunca silencioso
	Surfaces      map[string][]Receta
}

// Declared reports whether the recipe exists in the contract for a surface.
// Palette rule (S3d): not declared => hidden, no fallback, no error.
func (c Contrato) Declared(surface, name string) *Receta {
	for i := range c.Surfaces[surface] {
		if c.Surfaces[surface][i].Name == name {
			return &c.Surfaces[surface][i]
		}
	}
	return nil
}

// Visible returns non-private declared recipes of a surface.
func (c Contrato) Visible(surface string) []Receta {
	out := make([]Receta, 0, len(c.Surfaces[surface]))
	for _, r := range c.Surfaces[surface] {
		if !r.Private {
			out = append(out, r)
		}
	}
	return out
}

// Hint es un estado con receta de fix conocida: la UI debe renderizar el
// fix como ACCIÓN, no como palabra (S4c D5).
type Hint struct {
	Text   string
	Action string // receta raíz que lo resuelve ("up", …)
}

// Lock is one repo-level dev lock (v0.1.4, stale-safe).
// Alive iff a live pid's start-time equals Start (measured format:
// `ps -o lstart= -p PID` collapsed to single spaces).
type Lock struct {
	Repo      string
	Path      string
	Present   bool
	Pid       int
	StartedBy string
	Command   string
	Alive     bool // pid exists AND its lstart matches Start (locker-resolved)
	StartedAt string
	Start     string
}
