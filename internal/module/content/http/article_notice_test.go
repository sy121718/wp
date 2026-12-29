package contenthttp

import (
	"context"
	"errors"
	"fmt"
	contentservice "go_wp/internal/module/content/service"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

type articleBulkDeleteStub struct {
	*contentservice.Service
	failIDs         map[string]bool
	lastCategoryID  string
	lastCategoryIDs []string
	bulkDeleted     int
	bulkSkipped     int
}

func (s *articleBulkDeleteStub) Get(_ context.Context, req *contentdto.GetReq) (*contentdto.ContentResp, error) {
	if s.failIDs[req.ID] {
		return nil, contentenums.Err(contentenums.ErrNotFound)
	}
	return &contentdto.ContentResp{ID: req.ID, Slug: "post-" + req.ID, Data: map[string]any{"categorySlug": "news"}}, nil
}

func (s *articleBulkDeleteStub) ArticlePublishInputs(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error) {
	var out []*contentdto.ContentResp
	for _, id := range req.IDs {
		row, err := s.Get(ctx, &contentdto.GetReq{ProjectID: req.ProjectID, ID: id})
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *articleBulkDeleteStub) Delete(_ context.Context, req *contentdto.DeleteReq) error {
	if s.failIDs[req.ID] {
		return errors.New(contentenums.ErrNotFound)
	}
	return nil
}

func (s *articleBulkDeleteStub) BulkUpdateArticleCategory(_ context.Context, _ string, ids []string, categoryID string) error {
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	s.lastCategoryID = categoryID
	s.lastCategoryIDs = append([]string(nil), ids...)
	return nil
}

func (s *articleBulkDeleteStub) BulkDeleteArticleCategories(_ context.Context, _ string, ids []string) error {
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	if s.bulkSkipped > 0 {
		return contentenums.Err(contentenums.ErrCatChild)
	}
	return nil
}

// BulkDeleteArticles 复刻真实语义：先归一（去重 / 上限），任一失败整批拒绝。
func (s *articleBulkDeleteStub) BulkDeleteArticles(_ context.Context, _ string, raw []string) error {
	ids, err := bulkids.Normalize(raw)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	for _, id := range ids {
		if s.failIDs[id] {
			return errors.New(contentenums.ErrNotFound)
		}
	}
	return nil
}

func articleBulkTestEngine(s *articleBulkDeleteStub) *web.Router {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.POST("/admin/articles/bulk-delete", (&Handle{bulkDeleteArticles: s.BulkDeleteArticles}).ArticlesBulkDelete)
	return e
}

func articleBulkPost(e *web.Router, form url.Values) *httptest.ResponseRecorder {
	return articleBulkPostPath(e, "/admin/articles/bulk-delete", form)
}

func articleBulkPostPath(e *web.Router, path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestArticlesBulkDeleteRendersJumpPage(t *testing.T) {
	cases := []struct {
		name  string
		ids   []string
		state string
		want  string
	}{
		{name: "全成功", ids: []string{"a", "b"}, state: "ok", want: `"code":200`},
		// 全成或全败：任一条失败整批拒绝，只播报一句失败。
		{name: "部分失败", ids: []string{"a", "bad"}, state: "err", want: `"code":`},
		{name: "全部失败", ids: []string{"bad"}, state: "err", want: `"code":`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := articleBulkTestEngine(&articleBulkDeleteStub{failIDs: map[string]bool{"bad": true}})
			rec := articleBulkPost(e, url.Values{"ids": tc.ids})
			body := rec.Body.String()
			if rec.Header().Get("X-UI-Action") != "1" {
				t.Fatalf("应走统一 Action 出口：status=%d body=%s", rec.Code, body)
			}
			if tc.state == "ok" {
				if rec.Code != http.StatusOK {
					t.Fatalf("成功应 200，实际 %d（body=%s）", rec.Code, body)
				}
			} else {
				if rec.Code < 400 {
					t.Fatalf("失败应给真实 4xx，实际 %d（body=%s）", rec.Code, body)
				}
			}
			if !strings.Contains(body, tc.want) {
				t.Errorf("响应缺少 %q：%s", tc.want, body)
			}
		})
	}
}

func TestArticlesBulkDeleteNoSelectionRendersJumpPage(t *testing.T) {
	e := articleBulkTestEngine(&articleBulkDeleteStub{})
	rec := articleBulkPost(e, url.Values{})
	// 空选择不是「删了 0 条」的成功：整批拒绝，交统一 Action 出口。
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未选中应整批拒绝 400，实际 %d", rec.Code)
	}
	if rec.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("未选中应走统一 Action 出口：%s", rec.Body.String())
	}
}

func TestArticlesBulkDeleteLimitRendersControlledText(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		bulkids.MsgTooMany: {"zh-CN": bulkids.TooManyTemplate},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	e := articleBulkTestEngine(&articleBulkDeleteStub{})
	form := url.Values{}
	for i := 0; i < bulkids.MaxIDs+1; i++ {
		form.Add("ids", fmt.Sprintf("id-%03d", i))
	}
	rec := articleBulkPost(e, form)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超限应给真实 4xx，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(body, "一次最多操作") {
		t.Errorf("超限应给出受控提示：%s", body[:min(len(body), 240)])
	}
}

func TestArticlesPageIgnoresForgedResultQuery(t *testing.T) {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	// 整页模板取词依赖请求语言作用域；缺它渲染会失败，响应退成 204 空成功。
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	pageview.InstallOnRouter(e)
	e.GET("/admin/articles", (&Handle{listing: &articleSearchContentStub{total: 0}}).ArticlesPage).Page("admin/content/articles.html")
	if err := e.Group("/admin/articles").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/articles?err="+url.QueryEscape("伪造失败文案")+
			"&ok="+url.QueryEscape("伪造成功文案")+
			"&done="+url.QueryEscape("伪造批量文案"), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("列表页状态 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, forged := range []string{"伪造失败文案", "伪造成功文案", "伪造批量文案"} {
		if strings.Contains(body, forged) {
			t.Errorf("列表页仍回显查询参数里的伪造提示 %q", forged)
		}
	}
}

func TestArticleDeleteRendersJumpPageWithBusinessText(t *testing.T) {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.Group("").SuccessFragment().POST("/admin/articles/delete", (&Handle{delete: (&articleBulkDeleteStub{failIDs: map[string]bool{"bad": true}}).Delete}).ArticleDelete).OnSuccess(contentenums.OkDeleted, "文章已删除。")

	form := url.Values{"id": {"bad"}}
	req := httptest.NewRequest(http.MethodPost, "/admin/articles/delete", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code < 400 {
		t.Fatalf("业务失败应给真实 4xx，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-ui-error`) {
		t.Errorf("业务失败应走共享失败出口的受控错误区：%s", body[:min(len(body), 240)])
	}
	if !strings.Contains(body, `data-ui-error`) {
		t.Errorf("业务失败应是受控错误区：%s", body[:min(len(body), 400)])
	}
}

type articleBulkPublishStub struct {
	ArticleInstances
	instances   map[string]*presentationdto.InstanceResp
	rebuilt     []presentationdto.RebuildReq
	changedURLs []presentationdto.UpdateURLReq
	created     []string
	deleted     []string
	failBatch   bool
	batches     [][]presentationcontract.DetailTarget
	down        [][]string
}

func (p *articleBulkPublishStub) GetByEntity(_ context.Context, req *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error) {
	if p.instances != nil {
		if inst := p.instances[req.EntityID]; inst != nil {
			return inst, nil
		}
	}
	return nil, presentationenums.Err(presentationenums.ErrNotFound)
}

func (p *articleBulkPublishStub) CreateInstance(_ context.Context, req *presentationdto.CreateInstanceReq) (*presentationdto.InstanceResp, error) {
	p.created = append(p.created, req.EntityID)
	return &presentationdto.InstanceResp{ID: "inst-" + req.EntityID, ProjectID: req.ProjectID}, nil
}

func (p *articleBulkPublishStub) Rebuild(_ context.Context, req *presentationdto.RebuildReq) (*presentationdto.InstanceResp, error) {
	p.rebuilt = append(p.rebuilt, *req)
	return &presentationdto.InstanceResp{ID: "inst-" + req.EntityID, ProjectID: req.ProjectID}, nil
}

func (p *articleBulkPublishStub) UpdateURL(_ context.Context, req *presentationdto.UpdateURLReq) (*presentationdto.InstanceResp, error) {
	p.changedURLs = append(p.changedURLs, *req)
	return nil, nil
}

func (p *articleBulkPublishStub) PreviewInstance(context.Context, *presentationdto.PreviewInstanceReq) (*presentationdto.PreviewInstanceResp, error) {
	return nil, nil
}

func (p *articleBulkPublishStub) ReapplyPreset(context.Context, *presentationdto.ReapplyPresetReq) (*presentationdto.InstanceResp, error) {
	return nil, nil
}

func (p *articleBulkPublishStub) Delete(_ context.Context, req *presentationdto.DeleteReq) error {
	p.deleted = append(p.deleted, req.ID)
	return nil
}

func (p *articleBulkPublishStub) PublishDetails(_ context.Context, _, typ string, targets []presentationcontract.DetailTarget) error {
	p.batches = append(p.batches, targets)
	if p.failBatch || typ != "article" {
		return errors.New("批次构建失败")
	}
	return nil
}

func (p *articleBulkPublishStub) UnpublishDetails(_ context.Context, _, typ string, ids []string) error {
	if typ != "article" {
		return errors.New("实体类型不符")
	}
	p.down = append(p.down, ids)
	return nil
}

func articleBulkPublishTestEngine(svc *articleBulkDeleteStub, pub *articleBulkPublishStub) *web.Router {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := &Handle{editor: svc, articlePublishInputs: svc.ArticlePublishInputs, bulkDeleteArticles: svc.BulkDeleteArticles, bulkUpdateArticleCategory: svc.BulkUpdateArticleCategory, bulkDeleteArticleCategories: svc.BulkDeleteArticleCategories, publishInstances: pub, sites: &wave3bDefaultSiteStub{site: &projectcontract.SiteResp{ID: "site-main", ProjectID: "11111111-1111-1111-1111-111111111111"}}}
	e.Group("").SuccessFragment().POST("/admin/articles/rebuild", h.ArticleRebuild).OnSuccess(contentenums.PublishOkRebuilt, "已重新发布。")
	e.Group("").SuccessFragment().POST("/admin/articles/url", h.ArticleUpdateURL).OnSuccess(contentenums.PublishOkURLUpdated, "已改 URL。")
	e.Group("").SuccessFragment().POST("/admin/articles/bulk-publish", h.ArticlesBulkPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。")
	e.Group("").SuccessFragment().POST("/admin/articles/bulk-unpublish", h.ArticlesBulkUnpublish).OnSuccess(contentenums.PublishOkUnpublished, "已转为草稿并下线。")
	return e
}

func TestArticlesBulkPublishPreflightsAllArticles(t *testing.T) {
	pub := &articleBulkPublishStub{}
	e := articleBulkPublishTestEngine(&articleBulkDeleteStub{failIDs: map[string]bool{"a2": true}}, pub)
	rec := articleBulkPostPath(e, "/admin/articles/bulk-publish", url.Values{"projectId": {"11111111-1111-1111-1111-111111111111"}, "ids": {"a1", "a2"}})
	if rec.Code < 400 {
		t.Fatalf("第二篇预检失败时应拒绝整批，实际 %d", rec.Code)
	}
	if len(pub.batches) != 0 || len(pub.created) != 0 || len(pub.rebuilt) != 0 {
		t.Fatalf("预检失败前不应执行任何发布动作：created=%v rebuilt=%v", pub.created, pub.rebuilt)
	}
}

func TestArticlesBulkUnpublishPreflightsAllArticles(t *testing.T) {
	pub := &articleBulkPublishStub{instances: map[string]*presentationdto.InstanceResp{
		"a1": {ID: "inst-a1", ProjectID: "11111111-1111-1111-1111-111111111111"},
	}}
	e := articleBulkPublishTestEngine(&articleBulkDeleteStub{failIDs: map[string]bool{"a2": true}}, pub)
	rec := articleBulkPostPath(e, "/admin/articles/bulk-unpublish", url.Values{"projectId": {"11111111-1111-1111-1111-111111111111"}, "ids": {"a1", "a2"}})
	if rec.Code < 400 {
		t.Fatalf("第二篇预检失败时应拒绝整批下线，实际 %d", rec.Code)
	}
	if len(pub.down) != 0 || len(pub.deleted) != 0 {
		t.Fatalf("预检失败前不应删除任何实例：deleted=%v", pub.deleted)
	}
}

func TestArticlesBulkPublishNeverDeletesOnBatchFailure(t *testing.T) {
	pub := &articleBulkPublishStub{failBatch: true}
	e := articleBulkPublishTestEngine(&articleBulkDeleteStub{}, pub)
	rec := articleBulkPostPath(e, "/admin/articles/bulk-publish", url.Values{"projectId": {"11111111-1111-1111-1111-111111111111"}, "ids": {"a1", "a2"}})
	if rec.Code < 400 {
		t.Fatalf("第二篇执行失败时应返回错误，实际 %d", rec.Code)
	}
	if len(pub.batches) != 1 || len(pub.batches[0]) != 2 || len(pub.created)+len(pub.deleted)+len(pub.rebuilt) != 0 {
		t.Fatalf("控制器应只提交一次整批请求，不能逐条写入或猜测实例归属后补偿删除：%+v", pub)
	}
}

func TestArticlesBulkCategoryPublishUnpublishAndCategoryDelete(t *testing.T) {
	e := web.New(nil)
	pageview.InstallOnRouter(e)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	svc := &articleBulkDeleteStub{bulkDeleted: 2, bulkSkipped: 1}
	pub := &articleBulkPublishStub{
		instances: map[string]*presentationdto.InstanceResp{
			"a1": {ID: "inst-a1", ProjectID: "11111111-1111-1111-1111-111111111111"},
		},
	}
	h := &Handle{editor: svc, articlePublishInputs: svc.ArticlePublishInputs, bulkDeleteArticles: svc.BulkDeleteArticles, bulkUpdateArticleCategory: svc.BulkUpdateArticleCategory, bulkDeleteArticleCategories: svc.BulkDeleteArticleCategories, publishInstances: pub, sites: &wave3bDefaultSiteStub{site: &projectcontract.SiteResp{ID: "site-main", ProjectID: "11111111-1111-1111-1111-111111111111"}}}
	g := e.Group("").Fragment()
	g.SuccessFragment().POST("/admin/articles/bulk-category", h.ArticlesBulkCategory).OnSuccess(contentenums.OkSaved, "已保存。")
	g.SuccessFragment().POST("/admin/articles/bulk-publish", h.ArticlesBulkPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。")
	g.SuccessFragment().POST("/admin/articles/bulk-unpublish", h.ArticlesBulkUnpublish).OnSuccess(contentenums.PublishOkUnpublished, "已转为草稿并下线。")
	g.SuccessFragment().POST("/admin/article-categories/bulk-delete", h.ArticleCategoriesBulkDelete).OnSuccess(contentenums.OkDeleted, "已删除。")

	proj := "11111111-1111-1111-1111-111111111111"
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	recCat := post("/admin/articles/bulk-category", url.Values{"projectId": {proj}, "ids": {"a1", "a2"}, "categoryId": {"cat-9"}})
	if recCat.Code != http.StatusOK || svc.lastCategoryID != "cat-9" || len(svc.lastCategoryIDs) != 2 {
		t.Fatalf("批量改分类失败: code=%d cat=%q ids=%v body=%s", recCat.Code, svc.lastCategoryID, svc.lastCategoryIDs, recCat.Body.String())
	}

	recPub := post("/admin/articles/bulk-publish", url.Values{"projectId": {proj}, "ids": {"a1", "a2"}})
	if recPub.Code != http.StatusOK || len(pub.batches) != 1 || len(pub.batches[0]) != 2 || pub.batches[0][0].EntityID != "a1" || pub.batches[0][1].EntityID != "a2" || pub.batches[0][0].SiteID != "site-main" || pub.batches[0][1].SiteID != "site-main" || pub.batches[0][1].DefaultPath != "/article-news/post-a2" {
		t.Fatalf("批量发布行为不对: code=%d rebuilt=%v created=%v body=%s", recPub.Code, pub.rebuilt, pub.created, recPub.Body.String())
	}

	recUnpub := post("/admin/articles/bulk-unpublish", url.Values{"projectId": {proj}, "ids": {"a1", "a2"}})
	if recUnpub.Code != http.StatusOK || len(pub.down) != 1 || strings.Join(pub.down[0], ",") != "a1,a2" {
		t.Fatalf("批量转草稿行为不对: code=%d deleted=%v body=%s", recUnpub.Code, pub.deleted, recUnpub.Body.String())
	}

	recCatDel := post("/admin/article-categories/bulk-delete", url.Values{"projectId": {proj}, "ids": {"c1", "c2", "c3"}})
	if recCatDel.Code < 400 || !strings.Contains(recCatDel.Body.String(), `role="alert"`) {
		t.Fatalf("文章分类批量删除应返回错误片段: code=%d body=%s", recCatDel.Code, recCatDel.Body.String())
	}
}

type articleWriteSites struct {
	projectcontract.SiteReader
	list []projectcontract.SiteResp
	err  error
}

func (s articleWriteSites) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return s.list, s.err
}
func (s articleWriteSites) GetSite(_ context.Context, _, id string) (*projectcontract.SiteResp, error) {
	for i := range s.list {
		if s.list[i].ID == id {
			return &s.list[i], nil
		}
	}
	return &projectcontract.SiteResp{ID: id, ProjectID: "other"}, s.err
}

type articleSiteWrites struct {
	articleBulkPublishStub
	query    *presentationdto.GetByEntityReq
	switched string
}

func (p *articleSiteWrites) GetByEntity(_ context.Context, req *presentationdto.GetByEntityReq) (*presentationdto.InstanceResp, error) {
	p.query = req
	return &presentationdto.InstanceResp{ID: "inst-" + req.SiteID}, nil
}
func (p *articleSiteWrites) ReapplyPreset(_ context.Context, req *presentationdto.ReapplyPresetReq) (*presentationdto.InstanceResp, error) {
	p.switched = req.InstanceID
	return nil, nil
}

// 查询参数不能补齐写入站点，多站工程无目标时不允许触碰任一实例。
func TestArticlePublishActionsPreserveFormSite(t *testing.T) {
	const second = "00000000-0000-4000-8000-000000000005"
	sites := []projectcontract.SiteResp{{ID: importSiteID, ProjectID: importProjectID}, {ID: second, ProjectID: importProjectID}}
	for _, tc := range []struct {
		name, site, want string
		count, code      int
	}{
		{"明确第一站", importSiteID, importSiteID, 2, 200},
		{"明确第二站", second, second, 2, 200},
		{"单站缺省", "", importSiteID, 1, 200},
		{"多站缺省", "", "", 2, 400},
		{"外部站点", importOtherID, "", 2, 404},
		{"查站失败", "", "", 0, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pub := &articleSiteWrites{}
			reader := articleWriteSites{list: sites[:tc.count]}
			if tc.count == 0 {
				reader.err = errors.New("站点读取失败")
			}
			h := &Handle{sites: reader, publishInstances: pub}
			r := web.New(nil)
			pageview.InstallOnRouter(r)
			r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
			paths := map[string]func(*web.Ctx) error{
				"/admin/articles/rebuild":         h.ArticleRebuild,
				"/admin/articles/url":             h.ArticleUpdateURL,
				"/admin/articles/switch-template": h.ArticleSwitchTemplate,
			}
			if tc.code != 200 {
				paths["/admin/articles/publish"] = h.ArticlePublish
				paths["/admin/article-categories/publish"] = h.ArticleCategoryPublish
				paths["/admin/article-categories/reset"] = h.ArticleCategoryResetArchive
			}
			form := url.Values{"projectId": {importProjectID}, "id": {importArticleID}, "newPath": {"/news/updated"}, "withRedirect": {"1"}, "urlPath": {"/blog/new"}}
			if tc.site != "" {
				form.Set("siteId", tc.site)
			}
			for path, handler := range paths {
				r.POST(path, handler)
			}
			for path := range paths {
				rec := articleBulkPostPath(r, path+"?siteId="+importSiteID, form)
				if rec.Code != tc.code {
					t.Errorf("%s 状态=%d，期望=%d，响应=%s", path, rec.Code, tc.code, rec.Body.String())
				}
			}
			if tc.code != 200 {
				if len(pub.rebuilt)+len(pub.changedURLs)+len(pub.created) > 0 || pub.query != nil || pub.switched != "" {
					t.Fatal("无合法站点时仍读写发布实例")
				}
				return
			}
			rebuild := presentationdto.RebuildReq{ProjectID: importProjectID, EntityID: importArticleID, SiteID: tc.want, EntityType: "article", InstanceRole: "detail"}
			if len(pub.rebuilt) != 1 || pub.rebuilt[0] != rebuild {
				t.Errorf("重建请求未保留表单上下文 %+v", pub.rebuilt)
			}
			change := presentationdto.UpdateURLReq{EntityType: "article", EntityID: importArticleID, ProjectID: importProjectID, SiteID: tc.want, NewPath: "/news/updated", WithRedirect: true}
			if len(pub.changedURLs) != 1 || pub.changedURLs[0] != change {
				t.Errorf("改址请求未保留表单上下文 %+v", pub.changedURLs)
			}
			if pub.query == nil || pub.query.SiteID != tc.want || pub.query.ProjectID != importProjectID || pub.query.EntityID != importArticleID || pub.switched != "inst-"+tc.want {
				t.Errorf("切换模板未命中目标站点 %+v %s", pub.query, pub.switched)
			}
		})
	}
}
