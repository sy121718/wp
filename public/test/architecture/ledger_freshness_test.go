package architecture

import (
	"encoding/csv"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

// 模板增删和改名都必须同步当前清单。历史快照保留当时的路径和验收结论。
func TestTemplateMigrationInventory(t *testing.T) {
	root := repoRoot(t)
	read := func(name string, columns int) map[string][]string {
		t.Helper()
		f, err := os.Open(filepath.Join(root, "docs/ui-business-migration", name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		r := csv.NewReader(f)
		r.Comma = '\t'
		r.FieldsPerRecord = columns
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) < 2 || rows[0][0] != "路径" {
			t.Fatalf("%s 缺少模板清单", name)
		}
		entries := make(map[string][]string)
		for _, row := range rows[1:] {
			if _, exists := entries[row[0]]; exists {
				t.Errorf("%s 重复路径 %s", name, row[0])
			}
			for _, v := range row {
				if strings.TrimSpace(v) == "" {
					t.Errorf("%s 存在空字段 %s", name, row[0])
				}
			}
			entries[row[0]] = row
		}
		return entries
	}
	inventory := read("当前模板.tsv", 6)
	reviews := read("新增模板复核.tsv", 4)
	for _, dir := range []string{"internal/templates/admin", "internal/templates/workbench", "pkg/view/ui/templates/admin"} {
		err := fs.WalkDir(os.DirFS(root), dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".html") {
				return nil
			}
			row, ok := inventory[path]
			if !ok {
				t.Errorf("当前模板清单漏登 %s", path)
				return nil
			}
			_, reviewed := reviews[path]
			if (row[4] == "新增复核") != reviewed {
				t.Errorf("复核标记与逐项证据不一致 %s", path)
			}
			delete(inventory, path)
			delete(reviews, path)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for path := range inventory {
		t.Errorf("当前清单路径已退役 %s", path)
	}
	for path := range reviews {
		t.Errorf("新增复核路径未在当前清单匹配 %s", path)
	}
}

// TestScanRootsExist 保证每个门禁的扫描根真实存在，路径写错直接失败。
func TestScanRootsExist(t *testing.T) {
	root := repoRoot(t)
	roots := []string{
		"internal/module",
		"internal/routers",
		"internal/templates",
		"pkg",
		// 应用自有物料与公共 UI、工具模板都是真实的写表单来源。
		"internal/builder/extensions",
		"pkg/view/ui/templates",
		"pkg/builder",
	}
	for _, rel := range roots {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			t.Errorf("扫描根 %s 不存在：%v", rel, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("扫描根 %s 不是目录", rel)
		}
	}
}

// TestScanRootsAreNotEmpty 区分「违规为零」与「源文件为零」：
// 预期应有输入的扫描根一旦为空，必须显式失败。
func TestScanRootsAreNotEmpty(t *testing.T) {
	root := repoRoot(t)
	cases := []struct {
		root string
		ext  string
		min  int
	}{
		{root: "pkg", ext: ".go", min: 10},
		{root: filepath.Join("internal", "module"), ext: ".go", min: 100},
		{root: filepath.Join("internal", "templates"), ext: ".html", min: 50},
		{root: filepath.Join("internal", "builder", "extensions"), ext: ".html", min: 1},
		{root: filepath.Join("pkg", "view", "ui", "templates"), ext: ".html", min: 5},
		{root: filepath.Join("pkg", "builder"), ext: ".html", min: 5},
	}
	for _, c := range cases {
		count := 0
		err := filepath.WalkDir(filepath.Join(root, c.root), func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, c.ext) {
				count++
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败：%v", c.root, err)
		}
		if count < c.min {
			t.Errorf("扫描根 %s 只匹配到 %d 个 %s 文件（预期至少 %d）：扫描可能已经空转",
				c.root, count, c.ext, c.min)
		}
	}
}

// TestWriteContractArtifactPresent 保证字段门禁的数据源真实存在且有内容。
//
// 空契约或生成物缺失会让所有提交入口「不在契约里」，也可能被误当成全部对账；
// 两种情况都不能算门禁通过。
func TestWriteContractArtifactPresent(t *testing.T) {
	root := repoRoot(t)
	rel := "internal/templates/static/js/ui/write-contracts.json"
	path := filepath.Join(root, rel)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("写端点契约生成物缺失：%v（先跑 go run ./cmd/write-contracts）", err)
	}
	if info.Size() == 0 {
		t.Fatalf("写端点契约生成物为空：%s", rel)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取写端点契约生成物失败：%v", err)
	}
	var contracts map[string]struct{}
	if err := json.Unmarshal(b, &contracts); err != nil {
		t.Fatalf("写端点契约生成物不是合法 JSON 对象：%v", err)
	}
	if len(contracts) == 0 {
		t.Fatal("写端点契约没有条目：字段门禁会空转，不能算已对账")
	}
}

// TestWriteContractDTOsExist 校验生成物里的 DTO 仍能在源码中找到。
//
// 只校验「文件存在且非空」挡不住生成物整体过期：DTO 改名/删字段后契约仍会带着
// 旧名放行模板。这里把每条契约声明的 DTO 反查回源码目录，缺一个就说明生成物
// 需要重跑 `go run ./cmd/write-contracts`，或该端点已退役。
func TestWriteContractDTOsExist(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(root, "internal/templates/static/js/ui/write-contracts.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取写端点契约失败：%v", err)
	}
	var contracts map[string]struct {
		DTO     string `json:"dto"`
		Handler string `json:"handler"`
	}
	if err := json.Unmarshal(b, &contracts); err != nil {
		t.Fatalf("写端点契约不是合法 JSON 对象：%v", err)
	}
	if len(contracts) == 0 {
		t.Fatal("写端点契约没有条目")
	}

	// DTO 是 `<包路径>.Type`：只取最后一段类型名，在 internal/ 与 pkg/ 的声明里反查。
	// 这里不做包级精确匹配：契约里的包路径是按扫描前缀拼的，类型名才是唯一稳定锚点。
	typeDecls := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range []string{"internal", "pkg"} {
		for _, path := range goFilesUnder(t, filepath.Join(root, dir), func(string) bool { return true }) {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				continue
			}
			for _, decl := range f.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok {
					continue
				}
				for _, spec := range gd.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						typeDecls[ts.Name.Name] = true
					}
				}
			}
		}
	}

	var missing []string
	for key, spec := range contracts {
		if spec.DTO == "" {
			continue
		}
		name := spec.DTO[strings.LastIndex(spec.DTO, ".")+1:]
		if !typeDecls[name] {
			missing = append(missing, key+" → "+spec.DTO)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("写端点契约引用了源码里已不存在的 DTO（生成物过期，重跑 go run ./cmd/write-contracts）：\n%s",
			strings.Join(missing, "\n"))
	}
}
