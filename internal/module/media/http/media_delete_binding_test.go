package mediahttp

import (
	"context"
	mediaenums "go_wp/internal/module/media/enums"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// deleteProbeMedia 只记录删除是否真的落到 service：本用例只关心绑定层放不放行。
type deleteProbeMedia struct {
	got *mediadto.DeleteReq
}

func (s *deleteProbeMedia) Delete(_ context.Context, req *mediadto.DeleteReq) error {
	copied := *req
	s.got = &copied
	return nil
}

func TestMediaDeleteBinding(t *testing.T) {
	var tooMany []string
	for i := 1; i <= 101; i++ {
		tooMany = append(tooMany, strconv.Itoa(i))
	}
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"单个", `{"ids":["12"]}`, []string{"12"}},
		{"保留大整数", `{"ids":["9007199254740993","9223372036854775807"]}`, []string{"9007199254740993", "9223372036854775807"}},
		{"旧格式", `{"id":12}`, nil},
		{"数字数组", `{"ids":[12]}`, nil},
		{"重复", `{"ids":["12","12"]}`, nil},
		{"空", `{"ids":[]}`, nil},
		{"空项", `{"ids":[""]}`, nil},
		{"零", `{"ids":["0"]}`, nil},
		{"前置零", `{"ids":["01"]}`, nil},
		{"负数", `{"ids":["-1"]}`, nil},
		{"溢出", `{"ids":["9223372036854775808"]}`, nil},
		{"上限", `{"ids":["` + strings.Join(tooMany[:100], `","`) + `"]}`, tooMany[:100]},
		{"超限", `{"ids":["` + strings.Join(tooMany, `","`) + `"]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &deleteProbeMedia{}
			router := web.New(nil)
			view.InstallOnRouter(router)
			router.Scene("media").JSON().POST("/delete", (&Handle{attachments: attachmentActions{Delete: svc.Delete}}).Delete).OnSuccess(mediaenums.MsgSuccess)
			req := httptest.NewRequest(http.MethodPost, "/delete", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if tc.want == nil {
				if rec.Code != http.StatusBadRequest || svc.got != nil {
					t.Fatalf("无效请求应在绑定时拒绝：status=%d service=%+v", rec.Code, svc.got)
				}
				return
			}
			if rec.Code != http.StatusOK || svc.got == nil || !slices.Equal(svc.got.IDs, tc.want) {
				t.Fatalf("绑定后 ID 不符：status=%d service=%+v", rec.Code, svc.got)
			}
		})
	}
}

func TestMediaEditDeletePreservesStringID(t *testing.T) {
	svc := &deleteProbeMedia{}
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Scene("media").POST("/admin/media/delete", (&Handle{attachments: attachmentActions{Delete: svc.Delete}}).MediaEditDelete)
	req := httptest.NewRequest(http.MethodPost, "/admin/media/delete", strings.NewReader("id=9007199254740993"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-UI-Action") != "1" || svc.got == nil || !slices.Equal(svc.got.IDs, []string{"9007199254740993"}) {
		t.Fatalf("编辑页单删应复用数组契约并返回操作回执：%d %s %+v", rec.Code, rec.Body.String(), svc.got)
	}
}
