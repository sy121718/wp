package presentationservice

import (
	"context"
	"errors"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationmodel "go_wp/internal/module/presentation/model"
)

type stubSiteTemplateBindings struct {
	returnID string
	err      error

	calls      int
	gotProject string
	gotSite    string
	gotType    string
	gotRole    string
	gotExpl    string
	gotDef     string
}

func (s *stubSiteTemplateBindings) ResolveTemplateForSite(
	_ context.Context,
	projectID, siteID, entityType, role string,
	explicitTemplateID, projectDefaultID string,
) (string, error) {
	s.calls++
	s.gotProject = projectID
	s.gotSite = siteID
	s.gotType = entityType
	s.gotRole = role
	s.gotExpl = explicitTemplateID
	s.gotDef = projectDefaultID
	if s.err != nil {
		return "", s.err
	}
	if explicitTemplateID != "" {
		return explicitTemplateID, nil
	}
	if s.returnID != "" {
		return s.returnID, nil
	}
	return projectDefaultID, nil
}

type recordingTemplateService struct {
	stubTemplateService
	byID map[string]*contenttemplatecontract.ResolvedTemplate

	gotByIDCalls []string
	attrCalls    int
	scopedCalls  int
	byRoleCalls  int
	gotRole      string
}

func (r *recordingTemplateService) GetScoped(_ context.Context, _, id string) (*contenttemplatedto.TemplateResp, error) {
	if tpl, ok := r.byID[id]; ok {
		return &contenttemplatedto.TemplateResp{ID: tpl.TemplateID, EntityType: tpl.EntityType}, nil
	}
	return nil, errors.New("not found")
}

func (r *recordingTemplateService) ResolveTemplateByIDScoped(_ context.Context, _, id string) (*contenttemplatecontract.ResolvedTemplate, error) {
	r.gotByIDCalls = append(r.gotByIDCalls, id)
	if tpl, ok := r.byID[id]; ok {
		return tpl, nil
	}
	return nil, errors.New("not found")
}

func (r *recordingTemplateService) ResolveTemplateForAttributesScoped(_ context.Context, _, _, role string, attrs contenttemplatecontract.MatchAttributes) (*contenttemplatecontract.ResolvedTemplate, error) {
	r.attrCalls++
	r.gotRole = role
	r.gotAttrs = attrs
	return r.resolved, r.resolveErr
}

func (r *recordingTemplateService) ResolveTemplateScoped(_ context.Context, _, _ string) (*contenttemplatecontract.ResolvedTemplate, error) {
	r.scopedCalls++
	return r.resolved, r.resolveErr
}

func (r *recordingTemplateService) ResolveTemplateByRoleScoped(_ context.Context, _, _, role string) (*contenttemplatecontract.ResolvedTemplate, error) {
	r.byRoleCalls++
	r.gotRole = role
	return r.resolved, r.resolveErr
}

func TestResolveTemplateForSitePrecedenceExplicitOverSiteAndProject(t *testing.T) {
	templates := &recordingTemplateService{
		stubTemplateService: stubTemplateService{
			resolved: &contenttemplatecontract.ResolvedTemplate{TemplateID: "tpl-project", EntityType: "product"},
		},
		byID: map[string]*contenttemplatecontract.ResolvedTemplate{
			"tpl-explicit": {TemplateID: "tpl-explicit", EntityType: "product"},
			"tpl-site":     {TemplateID: "tpl-site", EntityType: "product"},
		},
	}
	bindings := &stubSiteTemplateBindings{returnID: "tpl-site"}
	svc := &Service{templates: templates}
	svc.Link(PresentationLinkDeps{SiteTemplateBindings: bindings})

	inst := &presentationmodel.InstanceEntity{
		ID:           "inst-1",
		ProjectID:    "proj-1",
		SiteID:       "site-a",
		EntityType:   "product",
		EntityID:     "prod-1",
		InstanceRole: "detail",
	}

	got, err := svc.resolveBoundTemplate(context.Background(), inst, "tpl-explicit")
	if err != nil {
		t.Fatalf("期望显式模板解析成功，实际错误: %v", err)
	}
	if got == nil || got.TemplateID != "tpl-explicit" {
		t.Fatalf("期望命中显式模板 tpl-explicit，实际: %+v", got)
	}
	if bindings.calls != 1 || bindings.gotSite != "site-a" || bindings.gotExpl != "tpl-explicit" || bindings.gotRole != "detail" {
		t.Fatalf("未按预期经 ResolveTemplateForSite 解析: %+v", bindings)
	}
	if templates.attrCalls != 0 || templates.scopedCalls != 0 {
		t.Fatalf("命中显式模板时不应回落工程默认")
	}
}

func TestResolveTemplateForSitePrecedenceSiteOverProject(t *testing.T) {
	templates := &recordingTemplateService{
		stubTemplateService: stubTemplateService{
			resolved: &contenttemplatecontract.ResolvedTemplate{TemplateID: "tpl-project", EntityType: "product"},
		},
		byID: map[string]*contenttemplatecontract.ResolvedTemplate{
			"tpl-site": {TemplateID: "tpl-site", EntityType: "product"},
		},
	}
	bindings := &stubSiteTemplateBindings{returnID: "tpl-site"}
	svc := &Service{templates: templates}
	svc.Link(PresentationLinkDeps{SiteTemplateBindings: bindings})

	inst := &presentationmodel.InstanceEntity{
		ID:           "inst-2",
		ProjectID:    "proj-1",
		SiteID:       "site-a",
		EntityType:   "product",
		EntityID:     "prod-2",
		InstanceRole: "detail",
	}

	got, err := svc.resolveBoundTemplate(context.Background(), inst, "")
	if err != nil {
		t.Fatalf("期望站点默认模板解析成功，实际错误: %v", err)
	}
	if got == nil || got.TemplateID != "tpl-site" {
		t.Fatalf("期望命中站点默认模板 tpl-site，实际: %+v", got)
	}
	if bindings.calls != 1 || bindings.gotProject != "proj-1" || bindings.gotSite != "site-a" || bindings.gotType != "product" || bindings.gotRole != "detail" {
		t.Fatalf("站点绑定参数不正确: %+v", bindings)
	}
	if templates.attrCalls != 0 || templates.scopedCalls != 0 {
		t.Fatalf("命中站点默认模板时不应回落工程默认")
	}
}

func TestResolveTemplateForSiteFallsBackToProjectDefaultWhenUnbound(t *testing.T) {
	templates := &recordingTemplateService{
		stubTemplateService: stubTemplateService{
			resolved: &contenttemplatecontract.ResolvedTemplate{TemplateID: "tpl-project", EntityType: "product"},
		},
		byID: map[string]*contenttemplatecontract.ResolvedTemplate{},
	}
	bindings := &stubSiteTemplateBindings{returnID: ""}
	svc := &Service{templates: templates}
	svc.Link(PresentationLinkDeps{SiteTemplateBindings: bindings})

	inst := &presentationmodel.InstanceEntity{
		ID:           "inst-3",
		ProjectID:    "proj-1",
		SiteID:       "site-b",
		EntityType:   "product",
		EntityID:     "prod-3",
		InstanceRole: "detail",
	}

	got, err := svc.resolveBoundTemplate(context.Background(), inst, "")
	if err != nil {
		t.Fatalf("无站点绑定时期望回落工程默认，实际错误: %v", err)
	}
	if got == nil || got.TemplateID != "tpl-project" {
		t.Fatalf("期望回落工程默认 tpl-project，实际: %+v", got)
	}
	if bindings.calls != 1 || bindings.gotSite != "site-b" {
		t.Fatalf("应先查询站点绑定再回落工程默认: %+v", bindings)
	}
	if templates.attrCalls != 1 || templates.gotRole != "detail" {
		t.Fatalf("期望通过工程默认解析: attrCalls=%d role=%q", templates.attrCalls, templates.gotRole)
	}

	// 无 entityID 且非 detail 角色时，回落到按角色解析的工程默认。
	gotRole, err := svc.resolveTemplateForSite(context.Background(), "proj-1", "site-b", "product", "archive", "", "")
	if err != nil || gotRole == nil || gotRole.TemplateID != "tpl-project" {
		t.Fatalf("无站点绑定(archive)期望回落工程默认，got=%+v err=%v", gotRole, err)
	}
	if templates.byRoleCalls != 1 || templates.gotRole != "archive" {
		t.Fatalf("期望调用 ResolveTemplateByRoleScoped(archive)，实际 calls=%d role=%q", templates.byRoleCalls, templates.gotRole)
	}
}

func TestResolveTemplateForSiteFailsClosedOnBindingError(t *testing.T) {
	wantErr := errors.New("db unavailable")
	templates := &recordingTemplateService{
		stubTemplateService: stubTemplateService{
			resolved: &contenttemplatecontract.ResolvedTemplate{TemplateID: "tpl-project", EntityType: "product"},
		},
	}
	bindings := &stubSiteTemplateBindings{err: wantErr}
	svc := &Service{templates: templates}
	svc.Link(PresentationLinkDeps{SiteTemplateBindings: bindings})

	inst := &presentationmodel.InstanceEntity{
		ID:           "inst-4",
		ProjectID:    "proj-1",
		SiteID:       "site-a",
		EntityType:   "product",
		EntityID:     "prod-4",
		InstanceRole: "detail",
	}

	_, err := svc.resolveBoundTemplate(context.Background(), inst, "")
	if !errors.Is(err, wantErr) {
		t.Fatalf("站点绑定查询出错时应 fail-closed 返回原错，实际: %v", err)
	}
	if templates.attrCalls != 0 || templates.scopedCalls != 0 {
		t.Fatalf("站点绑定查询出错时不得静默回落工程默认")
	}
}
