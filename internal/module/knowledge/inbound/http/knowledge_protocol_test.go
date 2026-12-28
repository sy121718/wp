package knowledgehttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	"go_wp/internal/templates"
	"go_wp/pkg/queue"
	"go_wp/pkg/rls"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

type protocolEmbeddingAI struct{}

func (protocolEmbeddingAI) Embed(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	vecs := make([][]float64, len(req.Input))
	for i := range vecs {
		v := make([]float64, 1536)
		v[0] = 1
		vecs[i] = v
	}
	return &aicontract.EmbeddingResult{Vectors: vecs}, nil
}

func (protocolEmbeddingAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return []aicontract.Provider{{
		ID: 1, ProviderKey: "fake", DisplayName: "Fake",
		Models: []aidto.ModelEntry{{ID: "mock"}},
	}}, nil
}

func seedProtocolSpace(t *testing.T, db *gorm.DB) (projectID, spaceID string) {
	t.Helper()
	projectID, spaceID = uuid.NewString(), uuid.NewString()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (?, 'Protocol Test', '{}'::jsonb, now(), now())`, projectID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO kb_embedding_spaces
			(id, project_id, space_key, name, provider_id, provider_key, model, dimensions, distance, normalization, status, last_error, create_time, update_time)
			VALUES (?, ?, 'main', 'Main', 1, 'fake', 'mock', 1536, 'cosine', 'l2', 'inactive', '', now(), now())`,
			spaceID, projectID).Error
	}); err != nil {
		t.Fatal(err)
	}
	return projectID, spaceID
}

func TestBuildSpaceHTTPFragmentAndStatusJSON(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return
	}
	var vectorEnabled int64
	if err := db.Table("pg_extension").Where("extname = ?", "vector").Count(&vectorEnabled).Error; err != nil || vectorEnabled == 0 {
		t.Skip("pgvector 未安装，跳过知识 HTTP 协议测试")
	}
	projectID, spaceID := seedProtocolSpace(t, db)
	provider := queue.NewPostgresProvider(db)
	if err := provider.Init(queue.Config{Enabled: true, Provider: "postgres", RunWorker: false}); err != nil {
		t.Fatalf("初始化 PG 队列失败: %v", err)
	}
	restore := queue.UseProvider(provider)
	defer restore()
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{AI: protocolEmbeddingAI{}})
	handle := knowledgehttp.NewKnowledgeHandle(svc)

	router := web.New(templates.NewJetHTMLRender("../../../../templates", true))
	view.InstallOnRouter(router)
	router.Use(view.FailureMiddleware(view.RenderFailure))
	router.Use(view.UseSuccess(view.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Set("user_id", int64(1))
		c.Next()
	})
	api := router.Group("/admin").Scene("knowledge").Page()
	api.Scene("knowledge.write").POST("/knowledge/spaces/build", handle.BuildSpace)
	api.JSON().GET("/knowledge/spaces/build/status", handle.BuildSpaceStatus)

	post := httptest.NewRequest(http.MethodPost, "/admin/knowledge/spaces/build",
		strings.NewReader(url.Values{"project": {projectID}, "space_id": {spaceID}}.Encode()))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postRec := httptest.NewRecorder()
	router.ServeHTTP(postRec, post)
	if postRec.Code != http.StatusOK || postRec.Header().Get("X-UI-Action") != "1" ||
		!strings.HasPrefix(postRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("Action 构建入口必须返回 X-UI-Action JSON：%d %q hdr=%q %s",
			postRec.Code, postRec.Header().Get("Content-Type"), postRec.Header().Get("X-UI-Action"), postRec.Body.String())
	}
	postEnv, err := support.ParseStandardResponse(postRec)
	if err != nil || postEnv.Code != http.StatusOK || postEnv.Message == "" {
		t.Fatalf("Action 构建入口应返回标准成功信封：%s err=%v", postRec.Body.String(), err)
	}

	get := httptest.NewRequest(http.MethodGet, "/admin/knowledge/spaces/build/status?project="+url.QueryEscape(projectID)+"&space_id="+url.QueryEscape(spaceID), nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, get)
	if getRec.Code != http.StatusOK || !strings.HasPrefix(getRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("状态入口必须返回 JSON：%d %q %s", getRec.Code, getRec.Header().Get("Content-Type"), getRec.Body.String())
	}
	envelope, err := support.ParseStandardResponse(getRec)
	if err != nil || envelope.Code != http.StatusOK || envelope.Message == "" {
		t.Fatalf("状态入口应返回标准 JSON 信封：%s err=%v", getRec.Body.String(), err)
	}
}

// TestAccountKnowledgeHTTP 验证真实表单绑定和控制器。测试路由直接给出服务器身份，
// 权限由知识服务的受控端口复核，公开与个人写入不能由请求正文互换。
func TestAccountKnowledgeHTTP(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{
		CanListProjects: func(int64) (bool, error) { return false, nil },
		CanPublish:      func(uid int64) (bool, error) { return uid == 77, nil },
	})
	h := knowledgehttp.NewKnowledgeHandle(svc)
	router := web.New(templates.NewJetHTMLRender("../../../../templates", true))
	view.InstallOnRouter(router)
	router.Use(view.FailureMiddleware(view.RenderFailure))
	router.Use(view.UseSuccess(view.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	area := router.Group("/admin/knowledge").Scene("knowledge").Page()
	area.GET("/search", h.Search).Fragment()
	writes := area.Scene("knowledge.write")
	writes.POST("/documents/save", h.Import)
	writes.POST("/platform/save", h.ImportPlatform)
	if err := area.BindViews(); err != nil {
		t.Fatal(err)
	}
	request := func(uid int64, path string, form url.Values, status int) string {
		t.Helper()
		method := http.MethodPost
		if form == nil {
			method = http.MethodGet
		}
		ctx := actor.WithActor(context.Background(), actor.Actor{ID: uid})
		req := httptest.NewRequestWithContext(ctx, method, "/admin/knowledge"+path, strings.NewReader(form.Encode()))
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status || (form != nil && rec.Header().Get("X-UI-Action") != "1") {
			t.Fatalf("%s 期望 %d 实际 %d %s", path, status, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	private := url.Values{"project": {""}, "doc_key": {"delivery"}, "title": {"个人快递说明"}, "content": {"仅本人可见的快递条款"}}
	shared := url.Values{"doc_key": {"delivery"}, "title": {"平台快递说明"}, "content": {"全部读者可见的快递条款"}}
	request(0, "/documents/save", private, 401)
	request(88, "/documents/save", private, 200)
	request(88, "/platform/save", shared, 403)
	request(77, "/platform/save", shared, 200)
	find := "/search?q=" + url.QueryEscape("快递")
	self := request(88, find, nil, 200)
	other := request(77, find, nil, 200)
	if !strings.Contains(self, "个人快递说明") || !strings.Contains(self, "平台快递说明") || strings.Contains(other, "个人快递说明") || !strings.Contains(other, "平台快递说明") {
		t.Fatalf("实际检索片段越界，本人 %s 其他账号 %s", self, other)
	}
	forged := find + "&project=" + uuid.NewString()
	request(88, forged, nil, 403)
	request(0, forged, nil, 401)
}
