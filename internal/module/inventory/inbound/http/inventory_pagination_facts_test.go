package inventoryhttp

import (
	"context"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web"
)

func paginationNavOf(body string) string {
	start := strings.Index(body, `<nav class="pagination"`)
	if start < 0 {
		return ""
	}
	rest := body[start:]
	end := strings.Index(rest, "</nav>")
	if end < 0 {
		return ""
	}
	return rest[:end+len("</nav>")]
}

type b3bInventoryFactsStub struct {
	*inventoryPageRenderStub
	movementsTotal int64
}

func (s *b3bInventoryFactsStub) CountMovements(context.Context, *inventorydto.ListMovementReq) (int64, error) {
	return s.movementsTotal, nil
}

func (s *b3bInventoryFactsStub) ListMovementsPage(_ context.Context, req *inventorydto.ListMovementReq) (*inventorydto.MovementPageResp, error) {
	if s.movementsErr != nil {
		return nil, s.movementsErr
	}
	page, size := 1, 50
	if req != nil {
		if req.Page > 0 {
			page = req.Page
		}
		if req.Size > 0 {
			size = req.Size
		}
	}
	return &inventorydto.MovementPageResp{
		List:  s.movements,
		Total: s.movementsTotal,
		Page:  pagination.ClampPage(page, size, s.movementsTotal), Pagination: pagination.NewPage(s.movementsTotal, page, size),
		Limit: size,
	}, nil
}

func TestInventoryMovementsPaginationFactsWiring(t *testing.T) {
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	stub := &b3bInventoryFactsStub{inventoryPageRenderStub: &inventoryPageRenderStub{}, movementsTotal: 120}
	router := newInventoryPageTestRouter(t, stub, &inventoryPageRenderProjects{})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/inventory/movements?project=project-1&sku=SKU-1&page=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("库存流水页返回 %d：%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	nav := paginationNavOf(body)
	if nav == "" {
		slot := "未渲染失败槽"
		if strings.Contains(body, "这一页的数据没能读出来") {
			slot = "渲染了失败槽（装载失败）"
		}
		t.Fatalf("三页数据却没渲染分页条（%s）—— handler 很可能没有把 pagination.Page 事实交给模板", slot)
	}
	for _, want := range []string{"project=project-1", "sku=SKU-1", "limit=50", "page=1", "page=3",

		`is-active">2</span>`,

		"共 120 条，第 51-100 条"} {
		if !strings.Contains(nav, want) {
			t.Errorf("分页条缺少 %q：\n%s", want, nav)
		}
	}
}

func inventoryFactsMapper(t *testing.T, target string) (*web.Ctx, *httptest.ResponseRecorder) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRequest(httptest.NewRequest(http.MethodGet, target, nil))
	return c, rec
}
func mustGinContext(t *testing.T, target string) *web.Ctx {
	t.Helper()
	c, _ := inventoryFactsMapper(t, target)
	return c
}
