package templates

import (
	"os"
	"strings"
	"testing"

	mediacontract "go_wp/internal/module/media/contract"
	pageview "go_wp/pkg/view"
)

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

// TestMediaUploadQueuePage 供浏览器加载完整的 Jet 页面，保留原始资产加载顺序。
func TestMediaUploadQueuePage(t *testing.T) {
	data := reviewBaseData("zh-CN")
	data["jsVer"] = "test"
	data["maxBytes"], data["maxSize"] = int64(8), "8 B"
	data["acceptAttr"], data["allowedExts"] = ".png", ".png"
	out, err := render(t, reviewSet(t), "admin/media/media_upload.html", data, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-uq-action="/api/media/upload"`, `data-uq-max-bytes="8"`, `data-uq-serial`, `data-uq-no-retry`, `data-uq-require-id="1"`, `name="category_id"`, `accept=".png"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少 %s", want)
		}
	}
	if file := os.Getenv("GOWP_MEDIA_UPLOAD_FIXTURE"); file != "" {
		if err := os.WriteFile(file, []byte(out), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMediaOptimizationRowSelection(t *testing.T) {
	const start = "/admin/media/optimization/start"
	for _, allowed := range []bool{true, false} {
		data := adminShellData()
		data["Attachments"] = []mediacontract.OptimizationAttachment{{ID: 17, Name: "a&b.png", Bytes: 42}}
		data["Jobs"] = []mediacontract.OptimizationJobInfo{}
		data["Report"] = (*mediacontract.OptimizationReport)(nil)
		data["canAccess"] = func(path string, method ...string) bool {
			return allowed && path == start && len(method) == 1 && method[0] == "POST"
		}
		data["resource"] = func(path, method string) *pageview.Resource {
			if path == start && method == "POST" && allowed {
				return &pageview.Resource{URL: start, Title: "选择图片开始优化"}
			}
			return nil
		}
		out, err := render(t, newAdminTestSet(), "admin/media/optimization", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{`action="` + start + `"`, `data-check-all`, `name="ids" value="17" data-check-item aria-label="a&amp;b.png"`} {
			if strings.Contains(out, marker) != allowed {
				t.Errorf("允许优化=%t，勾选表单标记不符 %s", allowed, marker)
			}
		}
	}
}
