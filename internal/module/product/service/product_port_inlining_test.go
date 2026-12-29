package productservice

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	productdto "go_wp/internal/module/product/dto"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
)

type inlineTemplatesStub struct {
	contenttemplatecontract.ContentTemplateService
	err error
}

func (s *inlineTemplatesStub) ResolveTemplateScoped(context.Context, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	return nil, s.err
}

type inlineInstanceStub struct {
	presentationcontract.PresentationService
	err         error
	snapshotErr error
	countErr    error
	attemptRow  *presentationcontract.PublishAttemptRow
}

func (s *inlineInstanceStub) GetByEntity(context.Context, *presentationcontract.GetByEntityReq) (*presentationcontract.InstanceResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &presentationcontract.InstanceResp{
		ID:                      "instance-1",
		TemplateID:              "template-1",
		RenderMode:              presentationcontract.RenderModeDocument,
		SourceTemplateVersionID: "tpl-v1",
	}, nil
}

func (s *inlineInstanceStub) ListSnapshots(context.Context, *presentationcontract.ListSnapshotsReq) ([]*presentationdto.SnapshotSummary, error) {
	return nil, s.snapshotErr
}

func (s *inlineInstanceStub) CountByTemplate(context.Context, *presentationcontract.CountByTemplateReq) (*presentationdto.CountByTemplateResp, error) {
	return nil, s.countErr
}

func (s *inlineInstanceStub) PublishAttempts(context.Context, string, string, string, int) (presentationcontract.PublishAttemptPage, error) {
	if s.attemptRow != nil {
		return presentationcontract.PublishAttemptPage{
			Rows:  []presentationcontract.PublishAttemptRow{*s.attemptRow},
			Total: 1,
		}, nil
	}
	return presentationcontract.PublishAttemptPage{}, nil
}

func TestDefaultTemplateDistinguishesAbsenceAndReadFailure(t *testing.T) {
	failure := errors.New("storage unavailable")
	missing := contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{{"未配置", missing, nil}, {"故障", failure, failure}} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewService(nil, productPageProjectStub{rows: []projectdto.ProjectResp{{ID: "project-1"}}}, stubMasterDataChanges{}, nil)
			s.Link(ProductLinkDeps{Templates: &inlineTemplatesStub{err: tc.err}})
			id, err := s.QueryDefaultDetailTemplate(context.Background(), "project-1")
			if id != "" || !errors.Is(err, tc.want) {
				t.Fatalf("id=%q err=%v，期望错误=%v", id, err, tc.want)
			}
		})
	}
}

func TestBoundTemplateDistinguishesAbsenceAndReadFailure(t *testing.T) {
	failure := errors.New("storage unavailable")
	missing := presentationenums.Err(presentationenums.ErrNotFound)
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{{"未创建", missing, nil}, {"故障", failure, failure}} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewService(nil, productPageProjectStub{rows: []projectdto.ProjectResp{{ID: "project-1"}}}, stubMasterDataChanges{}, nil)
			s.Link(ProductLinkDeps{Presentations: &inlineInstanceStub{err: tc.err}})
			bound, err := s.QueryBoundDetailTemplate(context.Background(), "project-1", "product-1")
			if bound.Exists || !errors.Is(err, tc.want) {
				t.Fatalf("bound=%+v err=%v，期望错误=%v", bound, err, tc.want)
			}
		})
	}
}

func TestDetailTemplatePanelPropagatesEveryReadFailure(t *testing.T) {
	failure := errors.New("storage unavailable")
	for _, tc := range []struct {
		name string
		pres *inlineInstanceStub
	}{
		{"绑定", &inlineInstanceStub{err: failure}},
		{"快照", &inlineInstanceStub{snapshotErr: failure}},
		{"引用计数", &inlineInstanceStub{countErr: failure}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewService(nil, productPageProjectStub{rows: []projectdto.ProjectResp{{ID: "project-1"}}}, stubMasterDataChanges{}, nil)
			s.Link(ProductLinkDeps{Templates: &inlineTemplatesStub{}, Presentations: tc.pres})
			_, err := s.QueryDetailTemplatePanel(context.Background(), "project-1", "product-1", "")
			if !errors.Is(err, failure) {
				t.Fatalf("读取错误不可降级为空事实：%v", err)
			}
		})
	}
}

func TestPublishAttemptsReturnsFactsWithoutInternalError(t *testing.T) {
	created := time.Date(2026, 10, 29, 1, 2, 3, 0, time.UTC)
	s := NewService(nil, productPageProjectStub{rows: []projectdto.ProjectResp{{ID: "project-1"}}}, stubMasterDataChanges{}, nil)
	s.Link(ProductLinkDeps{Presentations: &inlineInstanceStub{attemptRow: &presentationcontract.PublishAttemptRow{
		ID: 7, CreatedAt: created, Outcome: "failed", ErrorText: "private SQL driver credentials",
		Langs: []string{"zh-CN", "en-US"}, DurationMs: 1234, Attempts: 2,
	}}})
	result, err := s.ProductPublishAttempts(context.Background(), &productdto.PublishAttemptListReq{
		ProjectID: "project-1", ProductID: "product-1", Size: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || !result.Rows[0].CreatedAt.TimeOrZero().Equal(created) || result.Rows[0].DurationMs != 1234 || result.Rows[0].Attempts != 2 || len(result.Rows[0].Langs) != 2 {
		t.Fatalf("原始发布事实应保持不变：%+v", result)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"private", "SQL", "credentials", "errorText", "createdAtText", "attemptsText", "durationText", "langsText"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("JSON 不得携带内部异常或展示副本 %q：%s", forbidden, raw)
		}
	}
	if !strings.Contains(string(raw), `"createdAt":`+strconv.FormatInt(created.UnixMilli(), 10)) {
		t.Fatalf("时刻应使用 unix 毫秒：%s", raw)
	}
}
