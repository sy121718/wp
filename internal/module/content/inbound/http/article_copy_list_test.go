package contenthttp

import (
	"context"
	"errors"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
)

type stubArticleCopyPageService struct {
	pagecontract.PageService
	listReq  *pagedto.ArticleCopyListReq
	listResp []pagedto.ArticleCopyResp
	listErr  error
}

func (s *stubArticleCopyPageService) ListArticleCopies(_ context.Context,
	req *pagedto.ArticleCopyListReq) ([]pagedto.ArticleCopyResp, error) {
	s.listReq = req
	out := make([]pagedto.ArticleCopyResp, 0, len(s.listResp))
	for _, row := range s.listResp {
		// 真实端口按工程作用域返回，桩同样只在匹配工程时给出副本。
		if row.ProjectID == req.ProjectID {
			out = append(out, row)
		}
	}
	return out, s.listErr
}

// TestArticleCopyListViewStates 验证「由本文创建的独立页面」区块的取数与展示事实：
//   - 新建中 / 页面能力未装配 → 区块不显示；
//   - 查询结果只保留仍有产物（artifact id 非空）的已激活公开路径；
//   - 查询失败 → 明确失败态，而不是伪装成「一个都没有」；
//   - 只读取来源文章所属工程。
func TestArticleCopyListViewStates(t *testing.T) {
	projects := []contentdto.OptionResp{{ID: "p1", Name: "官网"}, {ID: "p2", Name: "商城"}}

	if v := contentservice.ArticleCopies(context.Background(), nil, "a1", "p1", projects); v.Visible {
		t.Error("页面能力未装配时区块不该显示")
	}
	if v := contentservice.ArticleCopies(context.Background(), &stubArticleCopyPageService{}, "", "p1", projects); v.Visible {
		t.Error("新建中（无 id）时区块不该显示")
	}

	artifactID := "art-1"
	pageSvc := &stubArticleCopyPageService{listResp: []pagedto.ArticleCopyResp{
		{
			PageID: "page-1", ProjectID: "p1", DraftPath: "/copy",
			Published: true,
			Publications: []pagedto.PagePublicationResp{
				{Lang: "zh-CN", ActivePath: "/copy", ArtifactID: &artifactID},
				{Lang: "en-US", ActivePath: "/en/copy"}, // 无 artifact id：视为未激活，不列出
			},
		},
	}}
	v := contentservice.ArticleCopies(context.Background(), pageSvc, "a1", "p1", projects)
	if !v.Visible || v.QueryFailed {
		t.Fatalf("正常查询应为可见且无失败: %+v", v)
	}
	if pageSvc.listReq == nil || pageSvc.listReq.ArticleID != "a1" || pageSvc.listReq.ProjectID != "p1" {
		t.Fatalf("查询应带上文章 id 与工程: %+v", pageSvc.listReq)
	}
	if len(v.Rows) != 1 {
		t.Fatalf("应有 1 条副本，实际 %d", len(v.Rows))
	}
	row := v.Rows[0]
	if row.PageID != "page-1" || row.DraftPath != "/copy" || row.ProjectName != "官网" {
		t.Fatalf("副本展示事实错误: %+v", row)
	}
	if len(row.Publications) != 1 || row.Publications[0].Lang != "zh-CN" {
		t.Fatalf("只应列出仍有产物的激活语言: %+v", row.Publications)
	}

	failing := &stubArticleCopyPageService{listErr: errors.New("boom")}
	if v := contentservice.ArticleCopies(context.Background(), failing, "a1", "p1", projects); !v.QueryFailed {
		t.Fatalf("查询失败应给出失败态: %+v", v)
	}
}
