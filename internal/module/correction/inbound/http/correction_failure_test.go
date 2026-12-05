package correctionhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	correctioncontract "go_wp/internal/module/correction/contract"
	"go_wp/pkg/web/webtest"
)

// failingCorrectionService 让更正执行失败：控制器必须把失败交出去，
// 不能回一个看起来成功的空响应。
type failingCorrectionService struct {
	correctioncontract.Service
}

func (failingCorrectionService) Correct(context.Context, *correctioncontract.CorrectReq) (*correctioncontract.Version, error) {
	return nil, errors.New("correction apply failed")
}

func TestCorrectionApplyReportsFailure(t *testing.T) {
	form := url.Values{
		"projectId":  {"11111111-1111-1111-1111-111111111111"},
		"docType":    {"page"},
		"docId":      {"22222222-2222-2222-2222-222222222222"},
		"reason":     {"typo"},
		"fieldKey":   {"title"},
		"fieldValue": {"新标题"},
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/corrections", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	c := webtest.Context(req, rec)
	h := &correctionHandle{svc: failingCorrectionService{}}
	h.Apply(c)
	if rec.Code < http.StatusBadRequest {
		t.Fatalf("service 失败必须回错误状态码，实际 %d %s", rec.Code, rec.Body.String())
	}
}
