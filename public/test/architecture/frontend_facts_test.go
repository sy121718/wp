package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 只约束业务事实的重复推算。图形坐标、显示精度和输入草稿仍由前端负责。
var businessArithmetic = regexp.MustCompile(`(?:\.[A-Za-z0-9_]*(?:Price|Amount|Total|Cost|Fee|Subtotal|Qty|Quantity|Sales|Revenue|Discount|SharePct|Stock)(?:Cents|Minor)?\b\s*[-+*/]|[-+*/]\s*[.\w]*\.(?:\w*(?:Amount|Quantity|SharePct|Price|Sales|Qty|Stock))\b)`)
var jetValues = regexp.MustCompile(`(?s)\{\{.*?\}\}|\s(?::[\w-]+|x-if|x-for)\s*=\s*(?:"[^"]*"|'[^']*')`)
var jetStrings = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

func computesFact(expr string) bool {
	if strings.HasPrefix(expr, "{{") {
		expr = strings.TrimSuffix(strings.TrimPrefix(expr, "{{-"), "-}}")
	} else {
		_, value, ok := strings.Cut(expr, "=")
		if !ok {
			return false
		}
		expr = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return businessArithmetic.MatchString(jetStrings.ReplaceAllString(expr, ""))
}

func TestTemplatesConsumeBusinessFacts(t *testing.T) {
	for _, dir := range []string{"internal/templates", "pkg/view/ui/templates", "pkg/builder", "internal/builder"} {
		walkTemplates(t, filepath.Join(repoRoot(t), dir), func(path, body string) {
			for _, expr := range jetValues.FindAllString(body, -1) {
				if computesFact(expr) {
					t.Errorf("%s 业务计算应由服务交付结果 %s", path, expr)
				}
			}
		})
	}
}

func TestFactArithmeticSamples(t *testing.T) {
	for src, want := range map[string]bool{
		`{{row.UnitPrice*row.Quantity}}`:                    true,
		`<span :data-qty="item.Quantity - item.Shipped">`:   true,
		`<button x-if='s.AvailableStock + s.Reserved > 0'>`: true,
		`{{sum = sum + seg.SharePct}}`:                      true,
		`{{money(r.Price, "USD")}}`:                         false,
		`{{t("eg","x.Price + y.Price")}}`:                   false,
		`{{- if row.Price -}}`:                              false,
		`{{depth + 1}}`:                                     false,
	} {
		got := false
		for _, expr := range jetValues.FindAllString(src, -1) {
			got = got || computesFact(expr)
		}
		if got != want {
			t.Errorf("%s 命中 %t", src, got)
		}
	}
}

func TestFrontendDoesNotRebuildServiceResults(t *testing.T) {
	for _, tc := range []struct{ file, pattern, hint string }{
		{"internal/templates/admin/order/components/order_overview_waterfall.html", `data-donut-item[^>]*:data-value=`, "环图直接使用服务给出的 SharePct"},
		{"pkg/view/ui/src/js/ui/micro_charts.ts", `\btotal\s*\+=|\.value\s*\*\s*100\s*\)\s*/\s*total`, "图形按入参比例绘制，不重算销售额占比"},
		{"internal/templates/src/js/home-workbench/index.ts", `\b(?:sys\s*\+\s*conv|win\s*-\s*used)\b`, "上下文用量与余量取自服务"},
		{"internal/templates/admin/inventory/drawers/inventory_transfer_action.html", `\w+\.ID\s*!=\s*\w+\.(?:From|To)WarehouseID`, "调拨仓候选需在服务层过滤"},
		{"internal/templates/src/js/ui/inventory_outbound_ship.ts", `\$\{need\}\s*/\s*\$\{need\}`, "批次分配量不能按需求量伪造"},
	} {
		b, err := os.ReadFile(filepath.Join(repoRoot(t), tc.file))
		if err != nil {
			t.Fatal(err)
		}
		if re := regexp.MustCompile(tc.pattern); re.Match(b) {
			t.Errorf("%s %s", tc.file, tc.hint)
		}
	}
}
