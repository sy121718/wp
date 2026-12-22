package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/publish"
)

// TestDualSiteSharedContactFormInboxAndReceiptIsolation 验证同工程双站共用 /contact 时：
// 1. FormInbox 通过 SiteOfPage 直取真实站点，不靠路径反查，不串站；
// 2. 删除 A 站 /contact（页面软删）时回执持久化 siteId=A，只撤 A 站物理软链，B 站 /contact 完好无损；
// 3. 删除 A 站与 B 站共享路径的重定向时只撤 A 站，B 站完好无损；
// 4. 路径重用后新页面收件箱为空且不串旧页面数据。
func TestDualSiteSharedContactFormInboxAndReceiptIsolation(t *testing.T) {
	db, pages, projectID := newPageService(t)
	ctx := context.Background()
	siteSvc := projectservice.NewSiteService(db, nil)
	siteA := defaultSiteIDForProject(t, db, projectID)
	siteBResp, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: projectID, Code: "shared-b", Name: "共用路径站点B",
		PrimaryDomain: "shared-b.example", DefaultLang: "zh-CN", EnabledLangs: []string{"zh-CN"},
	})
	if err != nil {
		t.Fatalf("创建站点 B 失败: %v", err)
	}
	siteB := siteBResp.ID

	pubSvc := pubservice.NewService(db)
	forms := presentationservice.NewService(db, nil, nil, projectservice.NewService(db), nil, pubSvc)
	forms.Link(presentationservice.PresentationLinkDeps{Page: pages.(presentationcontract.PublishedFormPages)})

	const sharedPath = "/contact"
	docA := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"contact","type":"core.form","props":{"fields":[{"name":"name","type":"text","label":"A站姓名"}]}}]}`)
	docB := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"contact","type":"core.form","props":{"fields":[{"name":"name","type":"text","label":"B站姓名"}]}}]}`)

	publishContact := func(siteID string, doc []byte) (string, *publish.Artifact) {
		t.Helper()
		p, cerr := pages.Create(ctx, &pagedto.CreateReq{
			ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
			DraftPath: sharedPath, DraftDocument: doc,
		})
		if cerr != nil {
			t.Fatalf("站点 %s 创建 %s 失败: %v", siteID, sharedPath, cerr)
		}
		if _, berr := pages.Build(ctx, &pagedto.BuildReq{ID: p.ID, Lang: "zh-CN"}); berr != nil {
			t.Fatalf("站点 %s 构建失败: %v", siteID, berr)
		}
		active, perr := pages.Publish(ctx, &pagedto.PublishReq{ID: p.ID, Lang: "zh-CN"})
		if perr != nil {
			t.Fatalf("站点 %s 发布失败: %v", siteID, perr)
		}
		store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
		art, gerr := store.GetArtifact(publish.ArtifactLocator(active.ActiveHash))
		if gerr != nil {
			t.Fatalf("读取产物失败: %v", gerr)
		}
		return p.ID, art
	}

	pageA, artA := publishContact(siteA, docA)
	pageB, artB := publishContact(siteB, docB)

	// 分别向 A、B 两站提交同名路径 /contact 的表单。
	for contract := range artA.Manifest.Forms {
		if err := forms.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{
			ProjectID: projectID, SourceSiteID: siteA, PagePath: sharedPath, Contract: contract,
			Fields: map[string]string{"name": "来自A站访客"},
		}, nil); err != nil {
			t.Fatalf("A站表单提交失败: %v", err)
		}
	}
	for contract := range artB.Manifest.Forms {
		if err := forms.SubmitSiteForm(ctx, &presentationdto.SiteFormSubmitReq{
			ProjectID: projectID, SourceSiteID: siteB, PagePath: sharedPath, Contract: contract,
			Fields: map[string]string{"name": "来自B站访客"},
		}, nil); err != nil {
			t.Fatalf("B站表单提交失败: %v", err)
		}
	}

	// 同路径双站并发存在时，FormInbox 必须经 SiteOfPage 精确隔离各自数据。
	boxA, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: pageA, Locale: "zh-CN"})
	if err != nil || boxA.Pagination.Total != 1 || boxA.Rows[0].Fields["name"] != "来自A站访客" {
		t.Fatalf("A站收件箱隔离失败: err=%v box=%+v", err, boxA)
	}
	boxB, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: pageB, Locale: "zh-CN"})
	if err != nil || boxB.Pagination.Total != 1 || boxB.Rows[0].Fields["name"] != "来自B站访客" {
		t.Fatalf("B站收件箱隔离失败: err=%v box=%+v", err, boxB)
	}

	// 删除 A 站页面：校验回执持久化 siteId=siteA，物理撤链仅影响 A 站，B 站 /contact 仍完好。
	if err := pages.Delete(ctx, &pagedto.DeleteReq{ID: pageA}); err != nil {
		t.Fatalf("删除 A 站页面失败: %v", err)
	}
	var receiptRaw string
	if err := db.Raw(`SELECT receipt_data::text FROM publication_receipts WHERE source_type = 'page' AND source_id = ? AND action = 'deactivate' ORDER BY id DESC LIMIT 1`, pageA).
		Scan(&receiptRaw).Error; err != nil || receiptRaw == "" {
		t.Fatalf("查询 A 站下线回执失败: err=%v raw=%q", err, receiptRaw)
	}
	var payload struct {
		SiteID string `json:"siteId"`
	}
	if err := json.Unmarshal([]byte(receiptRaw), &payload); err != nil || payload.SiteID != siteA {
		t.Fatalf("下线回执必须持久化 siteId=%s，实际 %q", siteA, receiptRaw)
	}
	spaceA, _ := publish.SpaceRoot(publish.ActiveRoot(), siteA)
	spaceB, _ := publish.SpaceRoot(publish.ActiveRoot(), siteB)
	if _, err := os.Lstat(filepath.Join(spaceA, "contact")); !os.IsNotExist(err) {
		t.Fatalf("A 站 /contact 物理链接应已被撤除，实际 err=%v", err)
	}
	bHTML, err := os.ReadFile(filepath.Join(spaceB, "contact", "index.html"))
	if err != nil || !strings.Contains(string(bHTML), "B站姓名") {
		t.Fatalf("B 站 /contact 物理产物不得受影响: err=%v html=%s", err, bHTML)
	}

	// A 站重用 /contact 路径发布新页面：新收件箱为空且不串旧数据。
	pageA2, _ := publishContact(siteA, docA)
	boxA2, err := forms.FormInbox(ctx, &presentationdto.SiteFormInboxQuery{PageID: pageA2, Locale: "zh-CN"})
	if err != nil || boxA2.Pagination.Total != 0 {
		t.Fatalf("A 站重用 /contact 后新页面收件箱应为空: err=%v total=%d", err, boxA2.Pagination.Total)
	}

	// 双站共享同一重定向源路径 /old-contact：删 A 不得影响 B。
	if _, err := pages.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SiteID: siteA, SourcePath: "/old-contact", TargetPath: "/contact", StatusCode: 301, Enabled: "1",
	}); err != nil {
		t.Fatalf("创建 A 站重定向失败: %v", err)
	}
	if _, err := pages.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SiteID: siteB, SourcePath: "/old-contact", TargetPath: "/contact", StatusCode: 301, Enabled: "1",
	}); err != nil {
		t.Fatalf("创建 B 站重定向失败: %v", err)
	}
	if err := pages.DeleteRedirect(ctx, &pagedto.RedirectDeleteReq{
		ProjectID: projectID, SiteID: siteA, Path: "/old-contact",
	}); err != nil {
		t.Fatalf("删除 A 站重定向失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(spaceA, "old-contact", "redirect.json")); !os.IsNotExist(err) {
		t.Fatalf("A 站 /old-contact 重定向应已撤除: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(spaceB, "old-contact", "redirect.json")); err != nil {
		t.Fatalf("B 站 /old-contact 重定向不得受影响: err=%v", err)
	}
}
