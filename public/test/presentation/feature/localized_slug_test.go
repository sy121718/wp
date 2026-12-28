package feature

import (
	"context"
	"strings"
	"testing"

	"gorm.io/gorm"

	l10nservice "go_wp/internal/module/l10n/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// 商品/文章这类展示实例与页面同构：本地化 slug 覆写后，发布路径换成
// 目标语种的 slug，另一语种的产物 hreflang 也要指向新路径。
func TestPresentationLocalizedSlugDrivesPublishAndHreflang(t *testing.T) {
	f := newLocalizedSlugFixture(t)
	ctx := context.Background()

	doc := localizedSlugDoc("商品详情")
	if _, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(doc), ConfirmDetach: true,
	}); err != nil {
		t.Fatalf("首次发布失败：%v", err)
	}

	before, err := f.pres.PublishedInstancePath(ctx, f.projectID, f.instance, "en-US")
	if err != nil {
		t.Fatalf("取发布路径失败：%v", err)
	}
	if before != "/en/menu-fence" {
		t.Fatalf("未覆写时应是规则拼接的路径，实际 %q", before)
	}

	draft, err := f.l10n.SaveDraft(ctx, l10nservice.DraftInput{
		ProjectID: f.projectID, EntityType: l10n.EntityPresentation, EntityID: f.instance,
		SlotPath: presentationservice.PresentationSlugSlot, Lang: "en-US", Text: "product-x",
	})
	if err != nil {
		t.Fatalf("写 slug 草稿失败：%v", err)
	}
	if _, err := f.l10n.ApproveDraft(ctx, l10nservice.ApproveInput{
		ProjectID: f.projectID, EntityType: l10n.EntityPresentation, EntityID: f.instance,
		SlotPath: presentationservice.PresentationSlugSlot, Lang: "en-US", ExpectedVersion: draft.Version,
	}); err != nil {
		t.Fatalf("审核 slug 失败：%v", err)
	}

	// 草稿/审核本身不改线上路径：必须重新发布才切换。
	still, err := f.pres.PublishedInstancePath(ctx, f.projectID, f.instance, "en-US")
	if err != nil {
		t.Fatalf("取发布路径失败：%v", err)
	}
	if still != before {
		t.Fatalf("审核 slug 后线上路径不应变化，实际 %q", still)
	}

	if _, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(localizedSlugDoc("商品详情 v2")), ConfirmDetach: true,
	}); err != nil {
		t.Fatalf("重新发布失败：%v", err)
	}

	if rr, rerr := f.l10n.RoutesFor(ctx, f.projectID, l10n.EntityRef{Type: l10n.EntityPresentation, ID: f.instance}, "/menu-fence", []string{"zh-CN", "en-US"}); rerr == nil {
		for _, e := range rr {
			t.Logf("route %s -> %s", e.Lang, e.Path)
		}
	} else {
		t.Logf("RoutesFor 失败: %v", rerr)
	}
	after, err := f.pres.PublishedInstancePath(ctx, f.projectID, f.instance, "en-US")
	if err != nil {
		t.Fatalf("取发布路径失败：%v", err)
	}
	if after != "/en/product-x" {
		t.Fatalf("发布后应切到本地化 slug，实际 %q", after)
	}

	html := f.readPublishedHTML(t, after)
	if !strings.Contains(html, "/en/product-x") {
		t.Fatalf("英文产物应声明自己的本地化路径，实际:\n%s", html)
	}
	if !strings.Contains(html, `hreflang="zh-CN"`) {
		t.Fatalf("英文产物应声明中文 alternate，实际:\n%s", html)
	}
	enHTML := f.readPublishedHTML(t, "/en/product-x")
	t.Logf("EN hreflang: %v", grepHreflang(enHTML))
	zhHTML := f.readPublishedHTML(t, "/menu-fence")
	t.Logf("ZH hreflang: %v", grepHreflang(zhHTML))
	if !strings.Contains(zhHTML, "/en/product-x") {
		t.Fatalf("中文产物应指向本地化的英文路径，实际:\n%s", zhHTML)
	}
}

const localizedSlugDocTmpl = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hd1","type":"core.heading","props":{"text":"%s"}}]}`

func localizedSlugDoc(text string) string {
	return strings.Replace(localizedSlugDocTmpl, "%s", text, 1)
}

type localizedSlugFixture struct {
	db        *gorm.DB
	pres      *presentationservice.Service
	l10n      *l10nservice.Service
	projectID string
	siteID    string
	instance  string
}

func (f *localizedSlugFixture) readPublishedHTML(t *testing.T, path string) string {
	t.Helper()
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	publication := sitePublicationStore(t, f.siteID)
	artifact, _, err := publication.ActiveArtifact(store, path)
	if err != nil || artifact == nil {
		t.Fatalf("读取激活产物 %s 失败：%v", path, err)
	}
	return string(artifact.Entries["index.html"])
}
func grepHreflang(html string) []string {
	out := []string{}
	for _, line := range strings.Split(html, "\n") {
		if strings.Contains(line, "hreflang") {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

func TestNavigationPathsRequireSiteAndActiveVersion(t *testing.T) {
	f := newLocalizedSlugFixture(t)
	ctx := t.Context()
	paths, err := f.pres.NavigationPaths(ctx, f.projectID, f.siteID, "article")
	if err != nil || len(paths) != 1 {
		t.Fatalf("已发布路径缺失 %v %v", paths, err)
	}
	for _, path := range paths {
		if path != "/menu-fence" {
			t.Fatalf("非默认发布路径 %s", path)
		}
	}
	paths, err = f.pres.NavigationPaths(ctx, f.projectID, "00000000-0000-4000-8000-000000000000", "article")
	if err != nil || len(paths) != 0 {
		t.Fatalf("不能返回相邻站点路径 %v %v", paths, err)
	}
}
