package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 发布写口必须显式传递作用域。站点实际归属和静态产物隔离由双站点集成测试验证。
func checkPresentationTargets(file *ast.File, report func(token.Pos, string)) {
	ports := map[string]bool{}
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if path != "go_wp/internal/module/presentation/contract" && path != "go_wp/internal/module/presentation/dto" {
			continue
		}
		name := "presentation" + filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		ports[name] = true
	}
	if len(ports) == 0 {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		typ, ok := lit.Type.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := typ.X.(*ast.Ident)
		if !ok || !ports[pkg.Name] {
			return true
		}
		switch typ.Sel.Name {
		case "RebuildReq", "CreateInstanceReq", "UpdateURLReq", "EnsureArchiveReq":
		default:
			return true
		}
		fields := map[string]bool{}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			if v, ok := kv.Value.(*ast.BasicLit); ok && v.Kind == token.STRING {
				val, _ := strconv.Unquote(v.Value)
				if strings.TrimSpace(val) == "" {
					continue
				}
			}
			fields[key.Name] = true
		}
		if typ.Sel.Name == "UpdateURLReq" && fields["ID"] {
			return true
		}
		for _, key := range []string{"ProjectID", "SiteID", "EntityType", "EntityID"} {
			if !fields[key] {
				report(lit.Pos(), typ.Sel.Name+" 缺少 "+key)
			}
		}
		return true
	})
}
func TestPresentationWriteTargets(t *testing.T) {
	files := token.NewFileSet()
	root := filepath.Join(repoRoot(t), "internal", "module")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "/module/presentation/") {
				entire, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
				if err != nil {
					return err
				}
				checkPresentationTargets(entire, func(pos token.Pos, msg string) { t.Errorf("%v %s", files.Position(pos), msg) })
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestPresentationWriteTargetExamples(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "sample.go", `package sample
 import p "go_wp/internal/module/presentation/contract"
 var _ = p.RebuildReq{ProjectID: pid, EntityType: kind, EntityID: id}
 var _ = p.UpdateURLReq{ProjectID: pid, SiteID:" ",EntityType: kind, EntityID:id}
 var _ = p.UpdateURLReq{ProjectID: pid, ID: instance}
 var _ = p.CreateInstanceReq{ProjectID: pid, SiteID: sid, EntityType: kind, EntityID:id}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	var issues []string
	checkPresentationTargets(file, func(_ token.Pos, msg string) { issues = append(issues, msg) })
	if strings.Join(issues, ",") != "RebuildReq 缺少 SiteID,UpdateURLReq 缺少 SiteID" {
		t.Fatal(issues)
	}
}
