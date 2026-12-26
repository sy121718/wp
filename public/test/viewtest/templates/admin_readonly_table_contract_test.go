package templates

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/view"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	reTableHeadTag = regexp.MustCompile(`<th[\s>]`)
	reColspanAttr  = regexp.MustCompile(`colspan="(\d+)"`)
)

func countTableHeadCols(t *testing.T, html string) int {
	t.Helper()
	theadStart := strings.Index(html, "<thead")
	theadEnd := strings.Index(html, "</thead>")
	if theadStart < 0 || theadEnd < 0 || theadEnd <= theadStart {
		t.Fatalf("渲染结果缺少完整 <thead>...</thead>")
	}
	return len(reTableHeadTag.FindAllString(html[theadStart:theadEnd], -1))
}

func assertEmptyColspanMatchesHead(t *testing.T, name, html string) {
	t.Helper()
	thCols := countTableHeadCols(t, html)
	tbodyStart := strings.Index(html, "<tbody")
	tbodyEnd := strings.Index(html, "</tbody>")
	if tbodyStart < 0 || tbodyEnd < 0 || tbodyEnd <= tbodyStart {
		t.Fatalf("%s 缺少完整 <tbody>...</tbody>", name)
	}
	tbody := html[tbodyStart:tbodyEnd]
	m := reColspanAttr.FindStringSubmatch(tbody)
	if len(m) != 2 {
		t.Fatalf("%s 空态 tbody 未找到 colspan 单元格：%s", name, tbody)
	}
	gotSpan, _ := strconv.Atoi(m[1])
	if gotSpan != thCols {
		t.Fatalf("%s 表头共有 %d 列，但空态 colspan=%d（对齐失败）", name, thCols, gotSpan)
	}
}

func TestAdminReadonlyTablesHideActionsAndChecksAcrossDomains(t *testing.T) {
	denyAll := func(string, ...string) bool { return false }
	allowAll := func(string, ...string) bool { return true }

	cases := []struct {
		name      string
		tpl       string
		writeBtns map[string]any
		buildData func(buttons map[string]any, canAccess func(string, ...string) bool) map[string]any
	}{
		{
			name:      "system/menus",
			tpl:       "admin/system/menus",
			writeBtns: map[string]any{"menu.create": true, "menu.update": true, "menu.delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"Rows": []any{}, "Parents": []any{}, "Buttons": btns, "canAccess": ca,
				}
			},
		},
		{
			name:      "product/products",
			tpl:       "admin/product/products",
			writeBtns: map[string]any{"product.create": true, "product.update": true, "product.delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"Scope": map[string]any{
						"ProjectID": "p1",
						"Projects":  []any{map[string]any{"ID": "p1", "Name": "官网"}},
					},
					"Query":            map[string]any{"Keyword": "", "Statuses": []string{}, "CategoryIDs": []string{}, "BrandIDs": []string{}, "TagIDs": []string{}, "AttrKey": "", "AttrValue": ""},
					"WarehouseOptions": []any{},
					"CategoryOptions":  []any{},
					"Categories":       []any{},
					"BrandOptions":     []any{},
					"Brands":           []any{},
					"TagOptions":       []any{},
					"Tags":             []any{},
					"Result":           map[string]any{"Items": []any{}, "HasAttrFilter": false, "HasFilter": false},
					"Rows":             []any{},
					"Total":            0,
					"MineOnly":         false,
					"BasePath":         "",
					"Buttons":          btns,
					"canAccess":        ca,
				}
			},
		},
		{
			name:      "order/coupons",
			tpl:       "admin/order/coupons",
			writeBtns: map[string]any{"order.coupon_create": true, "order.coupon_update": true, "order.coupon_delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"SelectedProject":   "p1",
					"Projects":          []any{map[string]any{"ID": "p1", "Name": "官网"}},
					"LoadErr":           "",
					"FilterStatus":      "",
					"FilterStatusValid": true,
					"FilterKeyword":     "",
					"StatusValues":      []string{},
					"StateLabels":       map[string]any{},
					"BasePath":          "/admin/coupons",
					"BackPath":          "",
					"RenderJump":        false,
					"ListQuery":         "",
					"Coupons":           []any{},
					"Pagination":        nil,
					"Buttons":           btns,
					"canAccess":         ca,
				}
			},
		},
		{
			name:      "inventory/inventory_reasons",
			tpl:       "admin/inventory/inventory_reasons",
			writeBtns: map[string]any{"inventory.reason_create": true, "inventory.reason_update": true, "inventory.reason_delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"SelectedProject": "p1",
					"Projects":        []any{map[string]any{"ID": "p1", "Name": "官网"}},
					"Directions":      []any{},
					"Reasons":         []any{},
					"ListQuery":       "",
					"Buttons":         btns,
					"canAccess":       ca,
				}
			},
		},
		{
			name:      "page/pages",
			tpl:       "admin/page/pages",
			writeBtns: map[string]any{"page.create": true, "page.draft_save": true, "page.publish": true, "page.delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"SelectedProject": "p1",
					"Projects":        []any{map[string]any{"ID": "p1", "Name": "官网"}},
					"Blueprints":      []any{},
					"Pages":           []any{},
					"Buttons":         btns,
					"canAccess":       ca,
				}
			},
		},
		{
			name:      "mail/mail_segments",
			tpl:       "admin/mail/mail_segments",
			writeBtns: map[string]any{"mail.segment_save": true, "mail.segment_delete": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return withKeys(view.ViewMap(&maildto.SegmentListResp{}), map[string]any{
					"Buttons":   btns,
					"canAccess": ca,
				})
			},
		},
		{
			name:      "comment/comments",
			tpl:       "admin/comment/comments",
			writeBtns: map[string]any{"comment.review": true},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"SelectedProject": "p1",
					"LoadErr":         "",
					"NoProject":       false,
					"Projects":        []any{map[string]any{"ID": "p1", "Name": "官网"}},
					"StatusOptions":   []any{},
					"EntityOptions":   []any{},
					"FilterKeyword":   "",
					"FilterEntityID":  "",
					"HasFilter":       false,
					"Keyword":         "",
					"Rows":            []any{},
					"Pagination":      nil,
					"Buttons":         btns,
					"canAccess":       ca,
				}
			},
		},
		{
			name:      "ai/skills",
			tpl:       "admin/ai/skills",
			writeBtns: map[string]any{},
			buildData: func(btns map[string]any, ca func(string, ...string) bool) map[string]any {
				return map[string]any{
					"Selected":  "p1",
					"Projects":  []any{map[string]any{"ID": "p1", "Name": "官网"}},
					"Skills":    []any{},
					"Runs":      []any{},
					"Buttons":   btns,
					"canAccess": ca,
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/只读隐藏操作列与多选列", func(t *testing.T) {
			out := renderAdminEmptyProbe(t, tc.tpl, tc.buildData(map[string]any{}, denyAll))
			if strings.Contains(out, `class="col-actions"`) {
				t.Fatalf("%s 只读渲染不应包含 class=\"col-actions\"", tc.name)
			}
			if strings.Contains(out, `class="col-check"`) || strings.Contains(out, `data-check-all`) {
				t.Fatalf("%s 只读渲染不应包含勾选列 col-check/data-check-all", tc.name)
			}
			if strings.Contains(out, `data-bulk-bar`) {
				t.Fatalf("%s 只读渲染不应包含批量操作条 data-bulk-bar", tc.name)
			}
			assertEmptyColspanMatchesHead(t, tc.name+"/readonly", out)
		})

		t.Run(tc.name+"/写权限保留操作列与表头对齐", func(t *testing.T) {
			out := renderAdminEmptyProbe(t, tc.tpl, tc.buildData(tc.writeBtns, allowAll))
			if !strings.Contains(out, `class="col-actions"`) {
				t.Fatalf("%s 具备写权限时应渲染 class=\"col-actions\"", tc.name)
			}
			assertEmptyColspanMatchesHead(t, tc.name+"/writable", out)
		})
	}
}
