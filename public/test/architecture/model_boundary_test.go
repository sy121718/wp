package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// allowedNonModelSuffixFiles 记录现存不以 _model.go 结尾的 model 目录非测试文件（只减不增）。
var allowedNonModelSuffixFiles = map[string]bool{
	"internal/module/admin/model/datarule_domain.go":                       true,
	"internal/module/build/model/build_job_seq.go":                         true,
	"internal/module/contenttemplate/model/contenttemplate_delete_tx.go":   true,
	"internal/module/contenttemplate/model/contenttemplate_tx.go":          true,
	"internal/module/navigation/model/navigation_errors.go":                true,
	"internal/module/navigation/model/navigation_translation_tx.go":        true,
	"internal/module/navigation/model/navigation_write_tx.go":              true,
	"internal/module/page/model/page_action_ref_tx.go":                     true,
	"internal/module/page/model/page_conversion_tx.go":                     true,
	"internal/module/page/model/page_delete_tx.go":                         true,
	"internal/module/page/model/page_template_ref_tx.go":                   true,
	"internal/module/page/model/page_theme_tx.go":                          true,
	"internal/module/page/model/page_tx.go":                                true,
	"internal/module/presentation/model/presentation_public_index.go":      true,
	"internal/module/presentation/model/presentation_target_dependency.go": true,
	"internal/module/presentation/model/presentation_template_ref_tx.go":   true,
	"internal/module/product/model/product_public_catalog.go":              true,
	"internal/module/product/model/product_variant_read_tx.go":             true,
	"internal/module/product/model/publish_record_page.go":                 true,
	"internal/module/project/model/theme_template_ref_tx.go":               true,
	"internal/module/publication/model/publication_paths_tx.go":            true,
	"internal/module/sysconfig/model/sysconfig_tx.go":                      true,
}

// walkModuleModelFiles 遍历 internal/module/<mod>/model 下的 Go 文件。
func walkModuleModelFiles(t *testing.T, fn func(rel, abs, name string)) {
	t.Helper()
	root := repoRoot(t)
	base := filepath.Join(root, "internal", "module")
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("读取 internal/module 失败：%v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		modelDir := filepath.Join(base, e.Name(), "model")
		if _, serr := os.Stat(modelDir); os.IsNotExist(serr) {
			continue
		}
		werr := filepath.WalkDir(modelDir, func(path string, d fs.DirEntry, ferr error) error {
			if ferr != nil {
				return ferr
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") {
				return nil
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				rel = path
			}
			fn(filepath.ToSlash(rel), path, name)
			return nil
		})
		if werr != nil {
			t.Fatalf("扫描 %s 失败：%v", modelDir, werr)
		}
	}
}

// TestModelDoesNotImportDTO 禁止 model 层反向依赖任何模块的 dto 或 service。
func TestModelDoesNotImportDTO(t *testing.T) {
	var violations []string

	walkModuleModelFiles(t, func(rel, abs, _ string) {
		imports, err := parseImports(abs)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", rel, err)
		}
		for _, imp := range imports {
			_, pkg, ok := splitModuleImport(imp)
			if !ok {
				continue
			}
			if pkg != "dto" && pkg != "service" &&
				!strings.Contains(imp, "/dto/") && !strings.Contains(imp, "/service/") {
				continue
			}
			violations = append(violations, rel+" -> "+imp)
		}
	})
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf("model 层禁止 import dto/service（共 %d 处）：\n  %s", len(violations), strings.Join(violations, "\n  "))
	}
}

// TestModelFileNaming 约束 internal/module/*/model 下的非测试文件必须以 _model.go 结尾。
func TestModelFileNaming(t *testing.T) {
	seenDebt := map[string]bool{}
	var violations []string

	walkModuleModelFiles(t, func(rel, _, name string) {
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_model.go") {
			return
		}
		if allowedNonModelSuffixFiles[rel] {
			seenDebt[rel] = true
			return
		}
		violations = append(violations, rel)
	})

	for rel := range allowedNonModelSuffixFiles {
		if !seenDebt[rel] {
			violations = append(violations, "历史文件已清理/改名，请从 allowedNonModelSuffixFiles 删除登记："+rel)
		}
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf("model 目录非测试文件必须以 _model.go 结尾（共 %d 处违规）：\n  %s", len(violations), strings.Join(violations, "\n  "))
	}
}
