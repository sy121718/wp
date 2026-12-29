package orderhttp

import (
	"context"
	"errors"
	orderservice "go_wp/internal/module/order/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type orderAPIFailureSource struct {
	*orderservice.Service
	err   error
	calls int
}

func (s *orderAPIFailureSource) GetOrder(context.Context, *orderdto.GetOrderReq) (*orderdto.OrderDetailResp, error) {
	s.calls++
	return nil, s.err
}

func (s *orderAPIFailureSource) GetCoupon(context.Context, uint64) (*orderdto.CouponResp, error) {
	s.calls++
	return nil, s.err
}

func (s *orderAPIFailureSource) GetReturn(context.Context, uint64) (*orderdto.ReturnDetailResp, error) {
	s.calls++
	return nil, s.err
}

func (s *orderAPIFailureSource) ListShipments(context.Context, *orderdto.ListShipmentReq) ([]*orderdto.ShipmentResp, error) {
	s.calls++
	return nil, s.err
}

func (s *orderAPIFailureSource) CreateAPIOrder(context.Context, *orderdto.CreateOrderReq) (*orderdto.CreateOrderResp, error) {
	s.calls++
	return nil, s.err
}

func (s *orderAPIFailureSource) SetRate(context.Context, *orderdto.SetRateReq) (*orderdto.RateResp, error) {
	s.calls++
	return nil, s.err
}

// 复用后台 API 的路由注册、绑定和共享响应出口，只有服务返回值由夹具控制。
func TestOrderAPIFailuresPreserveServiceStatus(t *testing.T) {
	private := errors.New("private SQLSTATE 42P01")
	missing := orderenums.Err(orderenums.ErrOrderNotFound)
	conflict := orderenums.Err(orderenums.ErrOrderFrozen)
	const create = `{"projectId":"p1","customerEmail":"guest@example.org"}`
	const rate = "projectId=p1&baseCode=USD&quoteCode=CNY&rate=7"
	for _, tc := range []struct {
		name, path, body string
		err              error
		status           int
	}{
		{"订单不存在", "/get?projectId=p1&orderId=12", "", missing, 404},
		{"商品明细继承订单错误", "/item/list?projectId=p1&orderId=12", "", missing, 404},
		{"日志读取故障", "/log/list?projectId=p1&orderId=12", "", private, 500},
		{"优惠码不存在", "/coupon/get?couponId=13", "", orderenums.Err(orderenums.ErrCouponNotFound), 404},
		{"退货不存在", "/return/get?returnId=14", "", orderenums.Err(orderenums.ErrReturnNotFound), 404},
		{"退货内部故障", "/return/get?returnId=14", "", private, 500},
		{"发货单内部故障", "/shipment/list?orderId=12", "", private, 500},
		{"创建冲突", "/create", create, conflict, 409},
		{"创建内部故障", "/create", create, private, 500},
		{"汇率写入故障", "/currency/rate", rate, private, 500},
		{"订单编号格式错误", "/get?orderId=bad", "", nil, 400},
		{"订单编号缺失", "/get?projectId=p1", "", nil, 400},
		{"创建请求损坏", "/create", "{", nil, 400},
		{"汇率缺少必填字段", "/currency/rate", "baseCode=USD", nil, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &orderAPIFailureSource{err: tc.err}
			router := web.New(nil)
			pageview.InstallOnRouter(router)
			setupOrderRoutes(router.Group("/api"), newOrderTestHandle(svc))
			method := http.MethodGet
			if tc.body != "" {
				method = http.MethodPost
			}
			req := httptest.NewRequest(method, "/api/order"+tc.path, strings.NewReader(tc.body))
			if tc.path == "/create" {
				req.Header.Set("Content-Type", "application/json")
			} else if tc.body != "" {
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			var reply struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != tc.status || reply.Code != tc.status || reply.Message == "" || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") || strings.Contains(rec.Body.String(), "SQLSTATE") {
				t.Fatalf("期望脱敏 JSON %d，实际 %d %s", tc.status, rec.Code, rec.Body.String())
			}
			if (tc.err == nil && svc.calls != 0) || (tc.err != nil && svc.calls != 1) {
				t.Fatalf("服务调用次数 %d", svc.calls)
			}
		})
	}
}
