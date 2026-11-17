package app

import (
	"strings"
	"testing"
)

type project struct{ Name string }
type cycleB struct{ A *cycleA }
type cycleA struct{ B *cycleB }
type product struct{ Project *project }
type reader interface{ ProjectName() string }

func (p *project) ProjectName() string { return p.Name }
func (p *product) ProjectName() string { return p.Project.Name }

func TestLazyResolutionIgnoresRegistrationOrder(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*product, error) {
		return &product{Project: MustGet[*project](a)}, nil
	})
	Provide(a, func(a *App) (*project, error) {
		return &project{Name: "wp"}, nil
	})
	if got := MustGet[*product](a).Project.Name; got != "wp" {
		t.Fatalf("project = %q", got)
	}
}

func TestBindReturnsConcreteInstance(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*project, error) { return &project{Name: "wp"}, nil })
	Bind[reader, *project](a)
	if got := MustGet[reader](a).ProjectName(); got != "wp" {
		t.Fatalf("bound project = %q", got)
	}
}

func TestMissingProviderReportsChain(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*product, error) {
		p, err := Get[*project](a)
		if err != nil {
			return nil, err
		}
		return &product{Project: p}, nil
	})
	_, err := Get[*product](a)
	if err == nil || !strings.Contains(err.Error(), "依赖未注册") || !strings.Contains(err.Error(), "依赖链") {
		t.Fatalf("missing provider error = %v", err)
	}
}

func TestCycleIsReported(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*cycleA, error) {
		b, err := Get[*cycleB](a)
		if err != nil {
			return nil, err
		}
		return &cycleA{B: b}, nil
	})
	Provide(a, func(a *App) (*cycleB, error) {
		aa, err := Get[*cycleA](a)
		if err != nil {
			return nil, err
		}
		return &cycleB{A: aa}, nil
	})
	_, err := Get[*cycleA](a)
	if err == nil || !strings.Contains(err.Error(), "依赖环") {
		t.Fatalf("cycle error = %v", err)
	}
}

func TestValidateBuildsRequiredOnly(t *testing.T) {
	a := New()
	built := false
	Provide(a, func(a *App) (*project, error) { return &project{Name: "wp"}, nil })
	ProvideOptional(a, func(a *App) (*product, error) {
		built = true
		return &product{}, nil
	})
	if err := Validate(a); err != nil {
		t.Fatal(err)
	}
	if built {
		t.Fatal("optional provider should not be built by Validate")
	}
}

func TestSealRejectsNewResolution(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*project, error) { return &project{Name: "wp"}, nil })
	Provide(a, func(a *App) (*product, error) { return &product{Project: MustGet[*project](a)}, nil })
	MustGet[*project](a)
	Seal(a)
	if _, err := Get[*product](a); err == nil || !strings.Contains(err.Error(), "封存") {
		t.Fatalf("sealed error = %v", err)
	}
	if got := MustGet[*project](a); got.Name != "wp" {
		t.Fatalf("cached project = %q", got.Name)
	}
}

func TestDuplicateProviderPanics(t *testing.T) {
	a := New()
	Provide(a, func(a *App) (*project, error) { return &project{}, nil })
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate Provide should panic")
		}
	}()
	Provide(a, func(a *App) (*project, error) { return &project{}, nil })
}
