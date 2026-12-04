package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestModuleManifestsAreValid 守 T38 阶段 2 的模块自包含协议：
//
//   - 模块在 inbound/http 暴露 package 级 `Manifest() modulekit.Manifest`；
//   - Manifest.Name 与模块目录同名；
//   - Tables 对应 public/schema/tables/<name>.sql，I18nShards 对应 public/lang/{zh-CN,en-US}/<name>.json；
//   - 同一张表 / 同一个词条分片只能有一个属主模块；
//   - 声明了 Manifest 的模块同时提供 ModuleManifest() 方法（满足 modulekit.Provider）。
//
// 共享表（如 setting_audit_logs）不进入任何模块的 Manifest，避免误判多属主。

type manifestDecl struct {
	module string
	file   string
	name   string
	tables []string
	shards []string
}

func parseManifestReturn(t *testing.T, path string, fd *ast.FuncDecl) (manifestDecl, bool) {
	t.Helper()
	if fd.Recv != nil || fd.Name.Name != "Manifest" || fd.Type.Params == nil || len(fd.Type.Params.List) != 0 {
		return manifestDecl{}, false
	}
	if fd.Type.Results == nil || len(fd.Type.Results.List) != 1 {
		return manifestDecl{}, false
	}
	sel, ok := fd.Type.Results.List[0].Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Manifest" {
		return manifestDecl{}, false
	}
	if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "modulekit" {
		return manifestDecl{}, false
	}
	if fd.Body == nil || len(fd.Body.List) != 1 {
		t.Errorf("%s：Manifest() 必须直接返回一个字面量（便于静态核对）", path)
		return manifestDecl{}, false
	}
	ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		t.Errorf("%s：Manifest() 必须直接返回字面量", path)
		return manifestDecl{}, false
	}
	lit, ok := ret.Results[0].(*ast.CompositeLit)
	if !ok {
		t.Errorf("%s：Manifest() 返回值必须是 modulekit.Manifest{...} 字面量", path)
		return manifestDecl{}, false
	}
	decl := manifestDecl{file: filepath.Base(path)}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Name":
			decl.name = stringLiteral(kv.Value)
		case "Tables":
			decl.tables = stringSlice(kv.Value)
		case "I18nShards":
			decl.shards = stringSlice(kv.Value)
		}
	}
	return decl, true
}

func stringLiteral(e ast.Expr) string {
	if bl, ok := e.(*ast.BasicLit); ok && bl.Kind == token.STRING {
		s, err := strconv.Unquote(bl.Value)
		if err == nil {
			return s
		}
	}
	return ""
}

func stringSlice(e ast.Expr) []string {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(lit.Elts))
	for _, elt := range lit.Elts {
		if s := stringLiteral(elt); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func TestModuleManifestsAreValid(t *testing.T) {
	root := repoRoot(t)
	moduleRoot := filepath.Join(root, "internal", "module")
	var files []string
	err := filepath.WalkDir(moduleRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if strings.Contains(filepath.ToSlash(path), "/inbound/http/") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描模块入口失败: %v", err)
	}
	sort.Strings(files)

	decls := map[string]manifestDecl{}
	hasMethod := map[string]bool{}
	hasModuleType := map[string]bool{}
	for _, path := range files {
		rel, _ := filepath.Rel(moduleRoot, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 2 {
			continue
		}
		module := parts[0]
		fset := token.NewFileSet()
		af, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", rel, perr)
		}
		for _, d := range af.Decls {
			gen, okGen := d.(*ast.GenDecl)
			if okGen && gen.Tok == token.TYPE {
				for _, spec := range gen.Specs {
					ts, okTS := spec.(*ast.TypeSpec)
					if !okTS {
						continue
					}
					if _, isStruct := ts.Type.(*ast.StructType); isStruct && strings.HasSuffix(ts.Name.Name, "Module") {
						hasModuleType[module] = true
					}
				}
				continue
			}
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fd.Recv != nil && fd.Name.Name == "ModuleManifest" {
				hasMethod[module] = true
			}
			if decl, ok := parseManifestReturn(t, rel, fd); ok {
				decl.module = module
				if prev, dup := decls[module]; dup {
					t.Errorf("%s：模块 %s 重复声明 Manifest（已有 %s）", decl.file, module, prev.file)
					continue
				}
				decls[module] = decl
			}
		}
	}
	if len(decls) == 0 {
		t.Fatal("没有扫描到任何 Manifest() —— 自包含协议判据成了空转")
	}

	entries, rerr := os.ReadDir(moduleRoot)
	if rerr != nil {
		t.Fatalf("读取模块根目录失败: %v", rerr)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, ok := decls[entry.Name()]; !ok {
			t.Errorf("模块 internal/module/%s 缺少 Manifest() 声明（T38 自包含协议）", entry.Name())
		}
	}

	tables := map[string]string{}
	shards := map[string]string{}
	for module, decl := range decls {
		if decl.name != module {
			t.Errorf("%s：Manifest.Name=%q 与模块目录 %q 不一致", decl.file, decl.name, module)
		}
		// 有 <X>Module 类型才要求 Provider 方法；无模块壳的横切包（如 i18n）只声明归属。
		if hasModuleType[module] && !hasMethod[module] {
			t.Errorf("%s：声明了 Manifest 但缺少 ModuleManifest() 方法（modulekit.Provider）", decl.file)
		}
		for _, table := range decl.tables {
			if strings.ContainsAny(table, `/\`) || strings.HasSuffix(table, ".sql") {
				t.Errorf("%s：表 %q 必须是文件名（不含路径与 .sql）", decl.file, table)
				continue
			}
			if prev, dup := tables[table]; dup {
				t.Errorf("表 %q 同时归属 %s 与 %s", table, prev, module)
			}
			tables[table] = module
			if _, statErr := os.Stat(filepath.Join(root, "public", "schema", "tables", table+".sql")); statErr != nil {
				t.Errorf("%s：表文件 public/schema/tables/%s.sql 不存在", decl.file, table)
			}
		}
		for _, shard := range decl.shards {
			if strings.ContainsAny(shard, `/\`) || strings.HasSuffix(shard, ".json") {
				t.Errorf("%s：词条分组 %q 必须是文件名（不含路径与 .json）", decl.file, shard)
				continue
			}
			if prev, dup := shards[shard]; dup {
				t.Errorf("词条分组 %q 同时归属 %s 与 %s", shard, prev, module)
			}
			shards[shard] = module
			if _, statErr := os.Stat(filepath.Join(root, "public", "lang", "zh-CN", shard+".json")); statErr != nil {
				t.Errorf("%s：词条分组 public/lang/zh-CN/%s.json 不存在", decl.file, shard)
			}
		}
	}
}
