package productservice

import (
	"context"
	"errors"
	"net/http"
	"testing"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	projectdto "go_wp/internal/module/project/dto"
)

type detailTemplatePortStub struct {
	contenttemplatecontract.ContentTemplateService
	calls []string
	err   error
}

func (p *detailTemplatePortStub) List(context.Context, *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	p.calls = append(p.calls, "Candidates")
	return nil, p.err
}

func (p *detailTemplatePortStub) ResolveTemplateScoped(context.Context, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	p.calls = append(p.calls, "Default")
	return nil, p.err
}

type detailPresentationPortStub struct {
	presentationcontract.PresentationService
	calls       []string
	err         error
	snapshotErr error
	countErr    error
}

func (p *detailPresentationPortStub) GetByEntity(context.Context, *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	p.calls = append(p.calls, "Bound")
	if p.err != nil {
		return nil, p.err
	}
	return &presentationcontract.InstanceResp{ID: "instance-1", TemplateID: "template-1", RenderMode: presentationcontract.RenderModeDocument}, nil
}

func (p *detailPresentationPortStub) ListSnapshots(context.Context, *presentationcontract.ListSnapshotsReq) ([]*presentationdto.SnapshotSummary, error) {
	return nil, p.snapshotErr
}

func (p *detailPresentationPortStub) CountByTemplate(context.Context, *presentationcontract.CountByTemplateReq) (*presentationdto.CountByTemplateResp, error) {
	return nil, p.countErr
}

func newDetailTemplateReadModel(projects []projectdto.ProjectResp, projectErr error, tpl *detailTemplatePortStub, pres *detailPresentationPortStub) (*Service, *productPageProjectStub) {
	ps := productPageProjectStub{rows: projects, err: projectErr}
	s, _, _ := newProductPageReadModel(ps)
	deps := ProductLinkDeps{}
	if tpl != nil {
		deps.Templates = tpl
	}
	if pres != nil {
		deps.Presentations = pres
	}
	s.Link(deps)
	return s, &ps
}

func TestDetailTemplateQueriesReturnUnmodifiedFacts(t *testing.T) {
	tpl := &detailTemplatePortStub{}
	pres := &detailPresentationPortStub{}
	s, _ := newDetailTemplateReadModel([]projectdto.ProjectResp{{ID: "p1"}}, nil, tpl, pres)
	candidates, err := s.QueryDetailTemplates(context.Background(), "p1")
	if err != nil || candidates == nil {
		t.Fatalf("候选空集应显式返回：%v %v", candidates, err)
	}
	_, _ = s.QueryDefaultDetailTemplate(context.Background(), "p1")
	_, _ = s.QueryBoundDetailTemplate(context.Background(), "p1", "prod-1")
	if len(tpl.calls)+len(pres.calls) != 3 {
		t.Fatalf("各查询只调用对应端口：%v %v", tpl.calls, pres.calls)
	}
}
func TestDetailTemplateScopeRejectsUnknownProjectBeforeQueries(t *testing.T) {
	tpl := &detailTemplatePortStub{}
	pres := &detailPresentationPortStub{}
	s, _ := newDetailTemplateReadModel([]projectdto.ProjectResp{{ID: "p1"}}, nil, tpl, pres)
	scope, err := s.ResolveCatalogScope(context.Background(), "does-not-exist")
	wantPageFailure(t, "未知工程", scope, err, http.StatusBadRequest)
	if len(tpl.calls)+len(pres.calls) != 0 {
		t.Fatalf("工程失败不应触发模板查询：%v %v", tpl.calls, pres.calls)
	}
}
func TestDetailTemplateScopePropagatesProjectFailure(t *testing.T) {
	tpl := &detailTemplatePortStub{}
	pres := &detailPresentationPortStub{}
	s, _ := newDetailTemplateReadModel(nil, errors.New("projects unavailable"), tpl, pres)
	scope, err := s.ResolveCatalogScope(context.Background(), "")
	wantPageFailure(t, "工程清单读不到", scope, err, http.StatusInternalServerError)
	if len(tpl.calls)+len(pres.calls) != 0 {
		t.Fatalf("工程失败不应触发模板查询：%v %v", tpl.calls, pres.calls)
	}
}

func TestDetailTemplateQueriesPropagatePortFailures(t *testing.T) {
	failure := errors.New("storage unavailable")
	s, _ := newDetailTemplateReadModel(nil, nil, &detailTemplatePortStub{err: failure}, &detailPresentationPortStub{err: failure})
	queries := []func() error{
		func() error { _, err := s.QueryDetailTemplates(context.Background(), "p1"); return err },
		func() error { _, err := s.QueryDefaultDetailTemplate(context.Background(), "p1"); return err },
		func() error { _, err := s.QueryBoundDetailTemplate(context.Background(), "p1", "prod-1"); return err },
		func() error { _, err := s.QueryDetailTemplatePanel(context.Background(), "p1", "prod-1"); return err },
	}
	for i, query := range queries {
		if err := query(); !errors.Is(err, failure) {
			t.Fatalf("查询 %d 吞掉读取错误：%v", i, err)
		}
	}
}
