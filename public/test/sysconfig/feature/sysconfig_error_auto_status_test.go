package feature

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/lang"
)

type errAutoFakeSvc struct {
	sysconfigcontract.Service
	err error
}

func (f errAutoFakeSvc) ListGroups(context.Context) ([]sysconfigcontract.Group, error) {
	return nil, f.err
}

func (f errAutoFakeSvc) ListDictOptions(context.Context, string) ([]sysconfigdto.DictOption, error) {
	return nil, nil
}

func (f errAutoFakeSvc) ListCountryOptions(context.Context, string) ([]sysconfigdto.CountryOption, error) {
	return nil, nil
}

func TestSysConfigErrorAutoStatusCode(t *testing.T) {
	seed := lang.MustLoad()
	words := map[string]map[string]string{}
	for _, key := range []string{sysconfigenums.ErrGroupNotFound, sysconfigenums.ErrInvalidParam, response.InternalKey} {
		words[key] = map[string]string{}
		for _, locale := range []string{"zh-CN", "en-US"} {
			entry, ok := seed.Lookup(locale, key)
			if !ok || entry.Value == "" {
				t.Fatalf("缺少 %s 的 %s 词条", locale, key)
			}
			if key != response.InternalKey {
				if code, ok := facing.StatusOf(sysconfigenums.Err(key)); !ok || code != entry.HTTPCode {
					t.Fatalf("%s %s 的词库状态 %d 与声明 %d 不一致", locale, key, entry.HTTPCode, code)
				}
			}
			words[key][locale] = entry.Value
		}
	}
	i18n.InjectForTest(words, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	for _, tc := range []struct {
		name string
		err  error
		code int
		key  string
	}{
		{"配置分组不存在", fmt.Errorf("private: %w", sysconfigenums.Err(sysconfigenums.ErrGroupNotFound)), http.StatusNotFound, sysconfigenums.ErrGroupNotFound},
		{"非法参数", sysconfigenums.Err(sysconfigenums.ErrInvalidParam), http.StatusBadRequest, sysconfigenums.ErrInvalidParam},
		{"基础设施错误", errors.New(`ERROR: relation "sys_configs" does not exist (SQLSTATE 42P01)`), http.StatusInternalServerError, response.InternalKey},
	} {
		for locale, want := range words[tc.key] {
			t.Run(tc.name+"/"+locale, func(t *testing.T) {
				router := web.New(nil)
				pageview.InstallOnRouter(router)
				handle := sysconfighttp.NewAdminHandle(errAutoFakeSvc{err: tc.err})
				router.Group("/api/sysconfig").Scene("sysconfig").JSON().GET("/get", handle.APIList)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sysconfig/get?lang="+locale, nil))
				var body struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != tc.code || body.Code != tc.code || body.Message != want {
					t.Errorf("期望 %d %s，实际 %d %s (%v)", tc.code, want, rec.Code, rec.Body, err)
				}
				for _, token := range []string{"private", "SQLSTATE", "relation", "sys_configs"} {
					if strings.Contains(rec.Body.String(), token) {
						t.Errorf("泄漏错误原文 %q", token)
					}
				}
			})
		}
	}
}
