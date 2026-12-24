package templates

import (
	"os"
	"strings"
	"testing"
)

func TestMediaPageSelectionContract(t *testing.T) {
	src, err := os.ReadFile("admin/media/media.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(src)
	for _, marker := range []string{
		`<section x-list-filter>`, `<section x-list-card`,
		`id="ml-check-all-grid"`, `id="ml-check-all-table"`,
		`id="ml-bulk-count"`, `id="ml-batch-download"`, `id="ml-batch-delete"`,
		`data-can-bulk`, `data-can-delete`,
		`data-can-cat-create`, `data-can-cat-update`, `data-can-cat-delete`,
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("媒体列表缺少 %s", marker)
		}
	}
	if strings.Contains(page, `data-check-all`) || strings.Contains(page, `data-check-item`) {
		t.Error("动态媒体勾选必须与静态 admin.js 选择器隔离")
	}
}

func TestMediaPagePermissionMatrixOmitsUnauthorizedControls(t *testing.T) {
	cases := []struct {
		name     string
		buttons  map[string]bool
		wantSubs []string
		denySubs []string
	}{
		{
			name:    "无任何写权限或批量权限",
			buttons: map[string]bool{},
			denySubs: []string{
				`id="ml-category-add"`,
				`id="ml-cat-modal"`,
				`id="ml-bulk-bar"`,
				`id="ml-batch-download"`,
				`id="ml-batch-delete"`,
				`id="ml-check-all-grid"`,
				`id="ml-check-all-table"`,
				`data-can-bulk="1"`,
				`data-can-delete="1"`,
				`data-can-cat-create="1"`,
				`data-can-cat-update="1"`,
				`data-can-cat-delete="1"`,
			},
		},
		{
			name:    "仅分类新增",
			buttons: map[string]bool{"media.category_create": true},
			wantSubs: []string{
				`id="ml-category-add"`,
				`id="ml-cat-modal"`,
				`data-can-cat-create="1"`,
			},
			denySubs: []string{
				`data-can-cat-update="1"`,
				`data-can-cat-delete="1"`,
				`id="ml-bulk-bar"`,
			},
		},
		{
			name:    "仅分类编辑",
			buttons: map[string]bool{"media.category_update": true},
			wantSubs: []string{
				`id="ml-cat-modal"`,
				`data-can-cat-update="1"`,
			},
			denySubs: []string{
				`id="ml-category-add"`,
				`data-can-cat-create="1"`,
				`data-can-cat-delete="1"`,
				`id="ml-bulk-bar"`,
			},
		},
		{
			name:    "仅分类删除",
			buttons: map[string]bool{"media.category_delete": true},
			wantSubs: []string{
				`data-can-cat-delete="1"`,
			},
			denySubs: []string{
				`id="ml-category-add"`,
				`id="ml-cat-modal"`,
				`data-can-cat-create="1"`,
				`data-can-cat-update="1"`,
				`id="ml-bulk-bar"`,
			},
		},
		{
			name:    "仅批量下载",
			buttons: map[string]bool{"media.download_batch": true},
			wantSubs: []string{
				`id="ml-bulk-bar"`,
				`id="ml-batch-download"`,
				`id="ml-check-all-grid"`,
				`id="ml-check-all-table"`,
				`data-can-bulk="1"`,
			},
			denySubs: []string{
				`id="ml-batch-delete"`,
				`data-can-delete="1"`,
				`id="ml-cat-modal"`,
			},
		},
		{
			name:    "仅删除",
			buttons: map[string]bool{"media.delete": true},
			wantSubs: []string{
				`id="ml-bulk-bar"`,
				`id="ml-batch-delete"`,
				`id="ml-check-all-grid"`,
				`id="ml-check-all-table"`,
				`data-can-bulk="1"`,
				`data-can-delete="1"`,
			},
			denySubs: []string{
				`id="ml-batch-download"`,
				`id="ml-cat-modal"`,
			},
		},
		{
			name: "下载删除与全部分类权限兼有",
			buttons: map[string]bool{
				"media.download_batch":  true,
				"media.delete":          true,
				"media.category_create": true,
				"media.category_update": true,
				"media.category_delete": true,
			},
			wantSubs: []string{
				`id="ml-category-add"`,
				`id="ml-cat-modal"`,
				`id="ml-bulk-bar"`,
				`id="ml-batch-download"`,
				`id="ml-batch-delete"`,
				`id="ml-check-all-grid"`,
				`id="ml-check-all-table"`,
				`data-can-bulk="1"`,
				`data-can-delete="1"`,
				`data-can-cat-create="1"`,
				`data-can-cat-update="1"`,
				`data-can-cat-delete="1"`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mediaPaths := map[string]string{
				"media.category_create": "/api/media/category/create",
				"media.category_update": "/api/media/category/update",
				"media.category_delete": "/api/media/category/delete",
				"media.download_batch":  "/api/media/download/batch",
				"media.delete":          "/api/media/delete",
			}
			data := map[string]any{
				"canAccess": func(path string, method ...string) bool {
					for code, p := range mediaPaths {
						if tc.buttons[code] && p == path {
							return true
						}
					}
					return false
				},
				"jsVer": "1",
			}
			out, err := render(t, groupDSet(t), "admin/media/media.html", data, groupDRenderScope())
			if err != nil {
				t.Fatalf("渲染媒体库失败: %v", err)
			}
			for _, w := range tc.wantSubs {
				if !strings.Contains(out, w) {
					t.Errorf("期望包含 %s", w)
				}
			}
			for _, d := range tc.denySubs {
				if strings.Contains(out, d) {
					t.Errorf("不应下发无权节点 %s", d)
				}
			}
		})
	}
}
