package feature

import (
	"context"
	"errors"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectservice "go_wp/internal/module/project/service"
	core "go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// canvasEntitySource 只声明「商品」这个实体类型与它认可的绑定字段，
// 不参与字段解析：这条用例验证的是落库文档，不是实体读取链路。
type canvasEntitySource struct{}

func (canvasEntitySource) EntityType() string       { return "product" }
func (canvasEntitySource) FieldWhitelist() []string { return []string{"name"} }

func (canvasEntitySource) ResolverFor(context.Context, string) (core.ContentResolver, error) {
	return nil, errors.New("画布沉淀用例不解析字段")
}

// 编辑器的 JSON 经真实处理器和服务落库，query 不得补齐或覆盖写 body。
func TestContentTemplateEditorJSONPersistsDocument(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	handle := contenttemplatehttp.NewHandle(env.templates)
	env.engine.POST("/api/contenttemplate/create", handle.Create).JSON().OnSuccess(contenttemplateenums.MsgCreateSuccess)
	env.engine.POST("/api/contenttemplate/update", handle.Update).JSON().OnSuccess(contenttemplateenums.MsgUpdateSuccess)
	post := func(path string, input any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		env.engine.ServeHTTP(rec, req)
		assertNoContentTemplateInternalLeak(t, "编辑器 JSON", rec.Body.String())
		return rec
	}
	created := post("/api/contenttemplate/create?name=query&projectId=query", &contenttemplatedto.CreateReq{
		ProjectID: env.projectID, EntityType: "header", Name: "编辑器模板",
		DraftDocument: json.RawMessage(contentTemplateAdminDoc),
	})
	var result struct {
		Data contenttemplatedto.TemplateResp `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || created.Code != http.StatusOK || result.Data.ID == "" {
		t.Fatalf("JSON 创建必须成功：status=%d body=%s err=%v", created.Code, created.Body.String(), err)
	}
	id := result.Data.ID
	document := strings.ReplaceAll(contentTemplateAdminDoc, "结构", "保存后的结构")
	updated := post("/api/contenttemplate/update?id=query", &contenttemplatedto.UpdateReq{
		ID: id, DraftDocument: json.RawMessage(document),
	})
	if updated.Code != http.StatusOK {
		t.Fatalf("JSON 更新必须成功：status=%d body=%s", updated.Code, updated.Body.String())
	}
	versions, err := env.templates.ListDetailVersions(t.Context(), env.projectID, "header")
	if err != nil || len(versions) != 1 || versions[0].ID != id || versions[0].Name != "编辑器模板" || versions[0].Version != 2 {
		t.Fatalf("详情模板列表应只返回最新版本：%+v err=%v", versions, err)
	}
	stored, err := env.templates.GetScoped(t.Context(), env.projectID, id)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name != "编辑器模板" || !strings.Contains(string(stored.DraftDocument), "保存后的结构") {
		t.Fatalf("落库必须来自 body 的工程、名称和文档：%+v", stored)
	}

	rejected := post("/api/contenttemplate/update?id="+id, map[string]any{"draftDocument": json.RawMessage(contentTemplateAdminDoc)})
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("query 不能补必填 id：status=%d body=%s", rejected.Code, rejected.Body.String())
	}
	after, err := env.templates.Get(t.Context(), &contenttemplatedto.GetReq{ID: id})
	if err != nil || string(after.DraftDocument) != string(stored.DraftDocument) {
		t.Fatalf("非法更新不得改变已存文档：after=%+v err=%v", after, err)
	}
}

// 工作台「另存为云模板」提交的是画布文档本体：节点绑定与集合循环必须原样落库。
// 后端只存不解释 —— 编辑器下次打开同一套模板时才能继续改这条绑定链路。
// 绑定校验要对照实体字段白名单，所以这条用例挂一个只声明字段的商品源桩，
// 不走商品读链路（读链路另有 feature 用例覆盖）。
func TestContentTemplateCreateKeepsCanvasBindings(t *testing.T) {
	env := newContentTemplateAdminEnv(t)
	if env == nil {
		return
	}
	registry := core.NewEntitySourceRegistry()
	if err := registry.Register(canvasEntitySource{}); err != nil {
		t.Fatalf("注册画布实体源失败：%v", err)
	}
	svc := contenttemplateservice.NewService(env.db, projectservice.NewService(env.db), registry)
	const canvasDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"静态标题","tag":"h2"},"bindings":{"text":{"field":"product.name","entityType":"product","entityId":"p1","hideWhenEmpty":true}}},{"id":"loop1","type":"core.collectionLoop","props":{"source":"content:product","limit":3},"children":[{"id":"t1","type":"core.text","props":{"text":"卡片标题"}}]}]}`
	created, err := svc.Create(context.Background(), &contenttemplatedto.CreateReq{
		ProjectID: env.projectID, EntityType: "product", TemplateRole: "detail",
		Name: "画布沉淀模板", DraftDocument: json.RawMessage(canvasDoc),
	})
	if err != nil || created == nil || created.ID == "" {
		t.Fatalf("画布文档另存为云模板必须成功：res=%+v err=%v", created, err)
	}
	stored, err := svc.GetScoped(context.Background(), env.projectID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 落库文档由服务端重新序列化（并合并主题），空格间距不保证与提交时一致。
	for _, needle := range []string{"core.collectionLoop", `"field": "product.name"`, `"hideWhenEmpty": true`, "卡片标题"} {
		if !strings.Contains(string(stored.DraftDocument), needle) {
			t.Fatalf("落库文档丢了画布事实（缺 %q）：%s", needle, string(stored.DraftDocument))
		}
	}
	if stored.EntityType != "product" || stored.TemplateRole != "detail" {
		t.Fatalf("实体类型与角色必须来自请求：%+v", stored)
	}
}
