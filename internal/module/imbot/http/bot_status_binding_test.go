package imbothttp

import (
	imbotdto "go_wp/internal/module/imbot/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBotStatusBinding(t *testing.T) {
	form := func(body string) *web.Ctx {
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest("POST", "/save?status=0", strings.NewReader(body)))
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return c
	}
	const id = "id=866e5dd0-727e-4f00-b062-04c0619b2670"
	for _, suffix := range []string{"", "&status=", "&status=1&status=0", "&status=2", "&status=0&" + id} {
		if _, err := binding.Form[imbotdto.BotStatusReq](form(id + suffix)); err == nil {
			t.Errorf("误接受 %q", suffix)
		}
	}
	for _, v := range []string{"0", "1"} {
		req, err := binding.Form[imbotdto.BotStatusReq](form(id + "&status=" + v))
		if err != nil || req.Status != int(v[0]-'0') {
			t.Errorf("启停绑定错误 %q %v", v, err)
		}
	}
	const fields = "name=test&platform=feishu&appId=app&appSecret=secret"
	for _, tc := range []struct {
		body string
		ok   bool
	}{{fields, false}, {fields + "&status=1", true}, {fields + "&status=1&status=0", false}, {fields + "&" + id, true}, {fields + "&" + id + "&status=0", false}} {
		if _, err := binding.Form[imbotdto.BotFormReq](form(tc.body)); (err == nil) != tc.ok {
			t.Errorf("保存状态字段校验错误 %q %v", tc.body, err)
		}
	}
}
