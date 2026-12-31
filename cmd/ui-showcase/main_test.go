package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var cjkRe = regexp.MustCompile(`[\p{Han}]`)

func stripSourcePre(html string) string {
	// 源码展示块 <pre class="sc-code">...</pre> 与实时示例同源（含中文兜底参数），
	// 英文渲染验收剔除源码块本身，仅检查界面可见文案、属性与说明。
	re := regexp.MustCompile(`(?s)<pre class="sc-code">.*?</pre>`)
	return re.ReplaceAllString(html, "")
}

func TestShowcaseAllItemsEnglishHasNoChineseLeak(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatalf("newShowcaseHandler 失败: %v", err)
	}
	for _, item := range catalog {
		req := httptest.NewRequest(http.MethodGet, "/?lang=en-US&item="+item.ID, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("item=%s 返回状态 %d: %s", item.ID, rec.Code, rec.Body.String())
		}
		visible := stripSourcePre(rec.Body.String())
		// 允许语言选择器里的 "中文" 选项。
		visible = strings.ReplaceAll(visible, ">中文</option>", ">ZH</option>")
		if m := cjkRe.FindStringIndex(visible); m != nil {
			start := max(0, m[0]-40)
			end := min(len(visible), m[1]+40)
			t.Errorf("英文页面 item=%s 仍有中文残留：%q", item.ID, visible[start:end])
		}
	}
	// 远程抽屉英文片段
	req := httptest.NewRequest(http.MethodGet, "/showcase/drawer-demo?lang=en-US", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("drawer-demo 状态 %d", rec.Code)
	}
	if cjkRe.MatchString(rec.Body.String()) {
		t.Errorf("英文远程抽屉仍有中文残留：%s", rec.Body.String())
	}
}

func TestShowcaseChineseAndEmptyFilter(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatalf("newShowcaseHandler 失败: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "离线开发专用") {
		t.Fatalf("中文首页渲染异常: code=%d", rec.Code)
	}
	reqEmpty := httptest.NewRequest(http.MethodGet, "/?lang=en-US&q=__no_such_item__", nil)
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK || !strings.Contains(recEmpty.Body.String(), "No components match current filter.") {
		t.Fatalf("英文空态渲染异常: code=%d", recEmpty.Code)
	}
}

func TestShowcaseMockEndpoints(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatalf("newShowcaseHandler 失败: %v", err)
	}
	for _, tc := range []struct {
		mode string
		code int
		want string
	}{
		{"ok", http.StatusOK, "Simulated save succeeded"},
		{"403", http.StatusForbidden, "Simulated 403"},
		{"field-error", http.StatusUnprocessableEntity, "Simulated validation error"},
	} {
		form := url.Values{"mode": {tc.mode}, "lang": {"en-US"}}
		req := httptest.NewRequest(http.MethodPost, "/showcase/mock-write", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code || rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("mock-write mode=%s 异常: code=%d hdr=%q body=%s", tc.mode, rec.Code, rec.Header().Get("X-UI-Action"), rec.Body.String())
		}
	}
	form := url.Values{"fail": {"1"}, "lang": {"en-US"}}
	req := httptest.NewRequest(http.MethodPost, "/showcase/switch-demo", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "rolled back") {
		t.Errorf("switch-demo 409 异常: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTreeSelectNativeDefaults(t *testing.T) {
	h, err := newShowcaseHandler()
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []struct{ code, search, empty string }{
		{"en-US", "Search options…", "No matching options"},
		{"zh-CN", "搜索选项…", "没有匹配项"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?lang="+language.code+"&item=scenario-v-tree-cascader", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("展示页返回 %d", rec.Code)
		}
		page := stripSourcePre(rec.Body.String())
		for id, value := range map[string]string{"sc-v-tree-sel": "tea-cup", "sc-v-casc-sel": "cn-zj-hz"} {
			selectHTML := regexp.MustCompile("(?s)<select id=\"" + id + "\".*?</select>").FindString(page)
			for _, attr := range []string{"data-wbs-search=\"" + language.search + "\"", "data-wbs-empty=\"" + language.empty + "\""} {
				if !strings.Contains(selectHTML, attr) {
					t.Errorf("%s %s 取词缺失 %s，实际 %s", language.code, id, attr, selectHTML)
				}
			}
			selected := regexp.MustCompile("<option [^>]* selected[^>]*>").FindAllString(selectHTML, -1)
			if len(selected) != 1 || !strings.Contains(selected[0], "value=\""+value+"\"") {
				t.Errorf("%s %s 无脚本选中项错误 %v", language.code, id, selected)
			}
		}
	}
}
