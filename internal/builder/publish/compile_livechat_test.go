package pipeline

import (
	"context"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
)

type stubLivechatProjectReader struct {
	settings []byte
}

func (s stubLivechatProjectReader) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return nil, nil
}
func (s stubLivechatProjectReader) ListProjectIDs(context.Context) ([]string, error) {
	return nil, nil
}
func (s stubLivechatProjectReader) ResolveProjectID(_ context.Context, id string) (string, error) {
	return id, nil
}
func (s stubLivechatProjectReader) Exists(context.Context, string) (bool, error) { return true, nil }
func (s stubLivechatProjectReader) Detail(context.Context, *projectcontract.DetailReq) (*projectcontract.ProjectResp, error) {
	return &projectcontract.ProjectResp{ID: "proj-1", Settings: json.RawMessage(s.settings)}, nil
}
func (s stubLivechatProjectReader) DefaultLocale(context.Context, string) (string, error) {
	return "zh-CN", nil
}
func (s stubLivechatProjectReader) EnabledLangs(context.Context, string) ([]string, error) {
	return []string{"zh-CN"}, nil
}
func (s stubLivechatProjectReader) SiteLangURLMode(context.Context, string) (string, error) {
	return "default_plain", nil
}
func (s stubLivechatProjectReader) GetTheme(context.Context, string) (*projectcontract.ThemeResp, error) {
	return nil, nil
}
func (s stubLivechatProjectReader) GetActiveTheme(context.Context, string) (*projectcontract.ThemeResp, error) {
	return nil, nil
}
func (s stubLivechatProjectReader) ListThemesByBlockID(context.Context, string) ([]projectcontract.ThemeResp, error) {
	return nil, nil
}

func TestAnalyticsCompileOptionsLivechatWidgetInjection(t *testing.T) {
	disabledOpts := AnalyticsCompileOptions(context.Background(), stubLivechatProjectReader{
		settings: []byte(`{"modules":{"livechat":{"enabled":false}}}`),
	}, "proj-1")
	if len(disabledOpts) != 0 {
		t.Fatalf("关闭悬浮球时不应该注入任何脚本，实际选项数=%d", len(disabledOpts))
	}

	enabledOpts := AnalyticsCompileOptions(context.Background(), stubLivechatProjectReader{
		settings: []byte(`{"bodyScripts":"<script>console.log(1)</script>","modules":{"livechat":{"enabled":true}}}`),
	}, "proj-1")
	if len(enabledOpts) != 1 {
		t.Fatalf("开启悬浮球并保留 bodyScripts 时应合并为 1 个 WithBodyScripts 选项，实际=%d", len(enabledOpts))
	}
}
