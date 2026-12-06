package usecase

import (
	"context"

	"localdev-gui/internal/domain"
	"localdev-gui/internal/port"
)

// Palette derives the command surface from the contract only.
// Rule S3d: a recipe that is not declared is hidden — no hardcoded
// fallback list, no error. This is what makes "todos los comandos"
// true without writing one screen per recipe (memo A4).
type Palette struct {
	Probe port.ContractProbe
}

// Entry is one palette row.
type Entry struct {
	domain.Receta
	Class        ActionClass
	NeedsConfirm bool
}

// Build returns the visible entries of both surfaces, sorted as delivered
// by the contract (already sorted by name upstream).
func (p Palette) Build(ctx context.Context, tree string) ([]Entry, error) {
	c, err := p.Probe.Probe(ctx, tree)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, surface := range []string{"root", "meta"} {
		for _, r := range c.Visible(surface) {
			out = append(out, Entry{
				Receta:       r,
				Class:        Classify(r.Name),
				NeedsConfirm: NeedsTypedConfirm(r.Name, nil),
			})
		}
	}
	return out, nil
}
