package contenttemplate

import (
	"context"
	"errors"
	"net/http"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	"go_wp/pkg/facing"
)

const entityTemplatesTestProjectID = "proj-1"

type ctScopeStub struct {
	contenttemplatecontract.ContentTemplateService
	lastList   *contenttemplatedto.ListReq
	listErr    error
	defaultID  string
}

func (s *ctScopeStub) List(_ context.Context, req *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error) {
	s.lastList = req
	if s.listErr != nil {
		return nil, s.listErr
	}
	isDef := s.defaultID == "t1"
	return []*contenttemplatedto.TemplateResp{{ID: "t1", Name: "本工程详情模板", IsDefault: isDef}}, nil
}

func TestEntityTemplatesCarriesProjectScope(t *testing.T) {
	stub := &ctScopeStub{}
	rows, err := New(stub).EntityTemplates(context.Background(), entityTemplatesTestProjectID, "product")
	if err != nil {
		t.Fatalf("读模板清单失败: %v", err)
	}
	if stub.lastList == nil {
		t.Fatal("List 一次都没被调用")
	}
	if stub.lastList.ProjectID != entityTemplatesTestProjectID {
		t.Fatalf("ListReq.ProjectID = %q，want %q —— 留空时内容模板侧在多工程部署下回 ErrProjRequired，"+
			"调用方按降级处理，模板卡片区静默变空", stub.lastList.ProjectID, entityTemplatesTestProjectID)
	}
	if stub.lastList.EntityType != "product" {
		t.Fatalf("ListReq.EntityType = %q，want %q", stub.lastList.EntityType, "product")
	}
	if len(rows) != 1 || rows[0].Name != "本工程详情模板" {
		t.Fatalf("适配器应把对方的行翻译成渲染视图，实际 %+v", rows)
	}
}

func TestDefaultEntityTemplateOnlyPropagatesListError(t *testing.T) {
	failure := facing.WithStatus(errors.New("模板读口错误"), http.StatusForbidden)
	id, err := New(&ctScopeStub{listErr: failure}).DefaultEntityTemplate(t.Context(), entityTemplatesTestProjectID, "product")
	if id != "" || !errors.Is(err, failure) {
		t.Fatalf("列表失败应透传错误，默认模板=%q，错误=%v", id, err)
	}
}

func TestEntityTemplateCatalogCarriesProjectScopeAndReadsIsDefaultOnce(t *testing.T) {
	stub := &ctScopeStub{defaultID: "t1"}
	items, defID, err := New(stub).EntityTemplateCatalog(context.Background(), entityTemplatesTestProjectID, "product")
	if err != nil {
		t.Fatalf("读取模板目录失败: %v", err)
	}
	if stub.lastList == nil || stub.lastList.ProjectID != entityTemplatesTestProjectID || stub.lastList.EntityType != "product" {
		t.Fatalf("ListReq = %+v，want ProjectID=%q EntityType=%q", stub.lastList, entityTemplatesTestProjectID, "product")
	}
	if len(items) != 1 || defID != "t1" {
		t.Fatalf("items=%+v, defID=%q，want defID=\"t1\"", items, defID)
	}
}
