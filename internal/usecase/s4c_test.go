package usecase

import (
	"context"
	"errors"
	"testing"

	"localdev-gui/internal/domain"
)

// S4c P0.1 (ruling C.1-i): el guard destructivo es del DOMINIO. La UI es un
// consumidor más; si otro caller (CLI, script, el propio e2e) intenta un
// destructivo sin token, RunServiceAction DEBE morir antes de construir argv.
func TestRunServiceActionDestructiveNeedsToken(t *testing.T) {
	fr := &fakeRunner{}
	sv := Services{Runner: fr, Locker: stubLocker{}}
	svc := Service{Repo: "svc-go", Path: "/abs/svc-go", Actions: []domain.Receta{
		{Name: "off"}, {Name: "purge"}, {Name: "status"}, {Name: "deploy"},
	}}
	for _, act := range []string{"off", "purge"} {
		if _, err := sv.RunServiceAction(context.Background(), "/abs", "demo", svc, act, nil, ""); !errors.Is(err, ErrConfirmRequired) {
			t.Fatalf("%s sin token: want ErrConfirmRequired, got %v", act, err)
		}
		if _, err := sv.RunServiceAction(context.Background(), "/abs", "demo", svc, act, nil, "otro-proyecto"); !errors.Is(err, ErrConfirmRequired) {
			t.Fatalf("%s token erróneo debe rechazar: %v", act, err)
		}
	}
	if _, err := sv.RunServiceAction(context.Background(), "/abs", "demo", svc, "off", nil, "demo"); err != nil {
		t.Fatalf("off con token exacto debe ejecutar: %v", err)
	}
	// lectura y mutación NO piden token
	if _, err := sv.RunServiceAction(context.Background(), "/abs", "demo", svc, "status", nil, ""); err != nil {
		t.Fatalf("status (lectura) sin token: %v", err)
	}
	if _, err := sv.RunServiceAction(context.Background(), "/abs", "demo", svc, "deploy", nil, ""); err != nil {
		t.Fatalf("deploy (mutación) sin token: %v", err)
	}
	// ejecutaron SOLO off+status+deploy (los 2 rechazos previos no llegan a argv)
	if len(fr.calls) != 3 {
		t.Fatalf("ejecuciones=%d want 3 (off+status+deploy)", len(fr.calls))
	}
}

// C.1-ii: desconocida = destructiva (default seguro).
func TestClassifyTable(t *testing.T) {
	cases := map[string]ActionClass{
		"doctor":                   ClassRead,
		"status":                   ClassRead,
		"logs":                     ClassRead,
		"gateway-test":             ClassRead,
		"up":                       ClassMutate,
		"deploy":                   ClassMutate,
		"new-project":              ClassMutate,
		"purge":                    ClassDestructive,
		"reset-db":                 ClassDestructive,
		"down":                     ClassDestructive,
		"off":                      ClassDestructive, // la que borró demo-dev
		"drain":                    ClassDestructive,
		"recipe-nueva-desconocida": ClassDestructive, // fail-safe
		"upgrade-project":          ClassMutate,
	}
	for name, want := range cases {
		if got := Classify(name); got != want {
			t.Fatalf("Classify(%s)=%d want %d", name, got, want)
		}
	}
	if !NeedsTypedConfirm("upgrade-project", []string{"demo", "--apply"}) {
		t.Fatal("upgrade-project --apply debe requerir token")
	}
	if NeedsTypedConfirm("upgrade-project", []string{"demo", "--check"}) {
		t.Fatal("upgrade-project --check es lectura de drift, sin token")
	}
}
