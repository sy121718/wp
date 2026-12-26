package orderservice

import (
	"testing"

	ordermodel "go_wp/internal/module/order/model"
)

func TestReturnActionsByStatus(t *testing.T) {
	for _, tc := range []struct {
		status                          string
		approve, reject, receive, retry bool
	}{
		{"requested", true, true, false, false},
		{"approved", false, false, true, false},
		{"received", false, false, false, true},
		{"completed", false, false, false, false},
		{"cancelled", false, false, false, false},
		{"rejected", false, false, false, false},
		{"unknown", false, false, false, false},
	} {
		e := &ordermodel.ReturnEntity{Status: tc.status}
		r := toReturnResp(e, nil, nil)
		if r.CanApprove != tc.approve || r.CanReject != tc.reject || r.CanReceive != tc.receive || r.CanRetryRefund != tc.retry {
			t.Errorf("%s 资格错误 %+v", tc.status, r)
		}
		e.ReturnInboundRef = "in"
		r = toReturnResp(e, nil, nil)
		if r.CanApprove || r.CanReject || r.CanReceive || r.CanRetryRefund {
			t.Errorf("%s 统一售后不应展示普通退货操作", tc.status)
		}
	}
}
