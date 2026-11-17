package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

const fixtureApp = `package app

type App struct{}
type Injector = App

func New() *App { return &App{} }
func Provide[T any](a *App, fn func(*App) (T, error)) {}
func ProvideOptional[T any](a *App, fn func(*App) (T, error)) {}
func Bind[I any, T any](a *App) {}
func Get[T any](a *App) (T, error) { var zero T; return zero, nil }
func MustGet[T any](a *App) T { var zero T; return zero }
`

func analyzeFixture(t *testing.T, files map[string]string) []diagnostic {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module fixture\n\ngo 1.22\n"
	files["app/app.go"] = fixtureApp
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir: dir,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	if packages.PrintErrors(pkgs) > 0 {
		t.Fatal("fixture has package errors")
	}
	g := newGraph("fixture/app")
	for _, pkg := range pkgs {
		g.collect(pkg)
	}
	return g.check()
}

func hasDiag(diags []diagnostic, substr string) bool {
	for _, d := range diags {
		if strings.Contains(d.msg, substr) {
			return true
		}
	}
	return false
}

func TestValidGraphInAnyOrder(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type Project struct{ Name string }
type Product struct{ Project *Project }

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*Product, error) {
		return &Product{Project: app.MustGet[*Project](a)}, nil
	})
	app.Provide(a, func(a *app.App) (*Project, error) {
		return &Project{Name: "wp"}, nil
	})
}
`,
	})
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
}

func TestMissingProvider(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type Project struct{}
type Product struct{ Project *Project }

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*Product, error) {
		return &Product{Project: app.MustGet[*Project](a)}, nil
	})
}
`,
	})
	if !hasDiag(diags, "没有 provider") {
		t.Fatalf("missing provider not reported: %+v", diags)
	}
}

func TestDuplicateProvider(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type Project struct{}

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*Project, error) { return &Project{}, nil })
	app.Provide(a, func(a *app.App) (*Project, error) { return &Project{}, nil })
}
`,
	})
	if !hasDiag(diags, "重复注册") {
		t.Fatalf("duplicate not reported: %+v", diags)
	}
}

func TestCycle(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type A struct{ B *B }
type B struct{ A *A }

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*A, error) {
		return &A{B: app.MustGet[*B](a)}, nil
	})
	app.Provide(a, func(a *app.App) (*B, error) {
		return &B{A: app.MustGet[*A](a)}, nil
	})
}
`,
	})
	if !hasDiag(diags, "依赖环") {
		t.Fatalf("cycle not reported: %+v", diags)
	}
}

func TestBindTypeMismatch(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type Reader interface{ Read() string }
type Product struct{}

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*Product, error) { return &Product{}, nil })
	app.Bind[Reader, *Product](a)
}
`,
	})
	if !hasDiag(diags, "未实现") {
		t.Fatalf("bind mismatch not reported: %+v", diags)
	}
}

func TestBindValid(t *testing.T) {
	diags := analyzeFixture(t, map[string]string{
		"main.go": `package fixture

import "fixture/app"

type Reader interface{ Read() string }
type Product struct{}

func (p *Product) Read() string { return "ok" }

func main() {
	a := app.New()
	app.Provide(a, func(a *app.App) (*Product, error) { return &Product{}, nil })
	app.Bind[Reader, *Product](a)
}
`,
	})
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
}
