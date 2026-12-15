package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// allowedOutboundFiles 精确锁定全仓合法的 outbound 源码（仅外部驱动与已批准真环适配）。
// 严禁为“传字段”或单向跨模块读/写新增二传手 outbound 包：消费方应直调下游 contract。
var allowedOutboundFiles = map[string]string{
	"internal/module/admin/outbound/assignables/assignables.go":            "跨多表可指派人目录投影",
	"internal/module/admin/outbound/datarules/datarules.go":                "数据权限规则底层适配器",
	"internal/module/ai/outbound/l10ntranslator/translator.go":             "l10n 基础层到 AI 翻译引擎断环适配",
	"internal/module/fx/outbound/ecb/provider.go":                          "外部欧央行汇率源 HTTP 驱动",
	"internal/module/payment/outbound/action.go":                           "外部支付动作抽象",
	"internal/module/payment/outbound/currency.go":                         "外部支付币种换算协议",
	"internal/module/payment/outbound/drivers/externalapp/externalapp.go":  "外部支付应用驱动",
	"internal/module/payment/outbound/drivers/mock/mock.go":                "内置模拟支付驱动",
	"internal/module/payment/outbound/drivers/offline/offline.go":          "线下支付驱动",
	"internal/module/payment/outbound/drivers/paypal/paypal.go":            "PayPal 外部网关驱动",
	"internal/module/payment/outbound/drivers/registry.go":                 "支付驱动注册表",
	"internal/module/payment/outbound/drivers/stripe/stripe.go":            "Stripe 外部网关驱动",
	"internal/module/payment/outbound/drivers/wintopay/wintopay.go":        "Wintopay 外部网关驱动",
	"internal/module/payment/outbound/gateway.go":                          "外部支付网关统一端口",
	"internal/module/sysconfig/outbound/runstat/runstat.go":                "只读运行期诊断指标适配器",
}

const maxOutboundFiles = 15

// TestCrossModuleOutboundAllowlist 守住 T66 假 outbound 清零成果：
// 全仓 outbound 源码总数不得超过 15，且任何未登记的新增 outbound 文件均直接红牌拦截。
func TestCrossModuleOutboundAllowlist(t *testing.T) {
	root := repoRoot(t)
	modRoot := filepath.Join(root, "internal/module")

	var found []string
	err := filepath.WalkDir(modRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != modRoot && skipArchScanDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		parts := strings.Split(relSlash, "/")
		if len(parts) >= 5 && parts[0] == "internal" && parts[1] == "module" && parts[3] == "outbound" {
			found = append(found, relSlash)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 internal/module/*/outbound 失败: %v", err)
	}
	sort.Strings(found)

	if len(found) > maxOutboundFiles {
		t.Errorf("全仓 outbound 源码数量达到 %d（上限 %d）：不得新增二传手 outbound 包", len(found), maxOutboundFiles)
	}

	var unexpected []string
	for _, rel := range found {
		if _, ok := allowedOutboundFiles[rel]; !ok {
			unexpected = append(unexpected, rel)
		}
	}
	if len(unexpected) > 0 {
		t.Fatalf("发现未列入白名单的 outbound 文件（请改为直调下游 contract，严禁新增假 outbound 二传手）：\n  %s",
			strings.Join(unexpected, "\n  "))
	}
}

// TestServiceDownstreamContractFieldCap 守住「1 下游模块 = 1 依赖字段」收敛目标：
// 扫描全仓 internal/module/*/service 的 Service 结构体，对同一外部 xxxcontract 包声明超过 2 个字段即判失败。
func TestServiceDownstreamContractFieldCap(t *testing.T) {
	root := repoRoot(t)
	modRoot := filepath.Join(root, "internal/module")

	serviceDirs, err := filepath.Glob(filepath.Join(modRoot, "*/service"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(serviceDirs)

	fset := token.NewFileSet()
	var violations []string
	for _, dir := range serviceDirs {
		owner := filepath.Base(filepath.Dir(dir))
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(files)

		contractFields := map[string][]string{}
		for _, fpath := range files {
			if strings.HasSuffix(fpath, "_test.go") {
				continue
			}
			f, perr := parser.ParseFile(fset, fpath, nil, 0)
			if perr != nil {
				t.Fatalf("解析 %s 失败: %v", fpath, perr)
			}
			imports := map[string]string{}
			for _, imp := range f.Imports {
				impPath, uerr := strconv.Unquote(imp.Path.Value)
				if uerr != nil || !strings.HasPrefix(impPath, moduleImportPrefix) {
					continue
				}
				rest := strings.TrimPrefix(impPath, moduleImportPrefix)
				parts := strings.Split(rest, "/")
				if len(parts) != 2 || parts[1] != "contract" || parts[0] == owner {
					continue
				}
				localName := parts[0] + "contract"
				if imp.Name != nil && imp.Name.Name != "" && imp.Name.Name != "_" && imp.Name.Name != "." {
					localName = imp.Name.Name
				}
				imports[localName] = parts[0]
			}
			if len(imports) == 0 {
				continue
			}

			for _, decl := range f.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, sp := range gd.Specs {
					ts, ok := sp.(*ast.TypeSpec)
					if !ok || ts.Name.Name != "Service" {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok || st.Fields == nil {
						continue
					}
					for _, field := range st.Fields.List {
						targetMod := importedContractTarget(field.Type, imports)
						if targetMod == "" {
							continue
						}
						count := len(field.Names)
						if count == 0 {
							count = 1
						}
						for i := 0; i < count; i++ {
							fname := "<embedded>"
							if i < len(field.Names) {
								fname = field.Names[i].Name
							}
							contractFields[targetMod] = append(contractFields[targetMod],
								fmt.Sprintf("%s.%s", fname, exprString(field.Type)))
						}
					}
				}
			}
		}

		for targetMod, fields := range contractFields {
			if len(fields) > 2 {
				violations = append(violations, fmt.Sprintf("module %q 的 Service 对下游 %q/contract 声明了 %d 个字段（上限 2，目标 1）：[%s]",
					owner, targetMod, len(fields), strings.Join(fields, ", ")))
			}
		}
	}

	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("发现 Service 对单一下游模块拆分过多 contract 字段：\n  %s",
			strings.Join(violations, "\n  "))
	}
}

func importedContractTarget(expr ast.Expr, imports map[string]string) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return importedContractTarget(t.X, imports)
	case *ast.ArrayType:
		return importedContractTarget(t.Elt, imports)
	case *ast.SelectorExpr:
		id, ok := t.X.(*ast.Ident)
		if !ok {
			return ""
		}
		return imports[id.Name]
	default:
		return ""
	}
}

func exprString(expr ast.Expr) string {
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			return id.Name + "." + sel.Sel.Name
		}
	}
	return "contractType"
}
