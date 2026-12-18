package pipeline

import (
	"context"
	"html"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

func siteProjectDetail(ctx context.Context, project projectcontract.ProjectReader, projectID string) *projectcontract.ProjectResp {
	projectID = strings.TrimSpace(projectID)
	if project == nil || projectID == "" {
		return nil
	}
	p, err := project.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || p == nil {
		logger.Scene("build").With("project", projectID).
			Warn("读取站点设置失败（本次构建不注入统计代码与验证 meta）")
		return nil
	}
	return p
}

func livechatWidgetEnabled(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var root struct {
		Modules struct {
			Livechat struct {
				Enabled bool `json:"enabled"`
			} `json:"livechat"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return false
	}
	return root.Modules.Livechat.Enabled
}

func AnalyticsCompileOptions(ctx context.Context, project projectcontract.ProjectReader, projectID string) []builder.CompileOption {
	p := siteProjectDetail(ctx, project, projectID)
	if p == nil {
		return nil
	}
	settings := projectcontract.ParseSiteSettings(p.Settings)
	var opts []builder.CompileOption
	if strings.TrimSpace(settings.GA4MeasurementID) != "" {
		opts = append(opts, builder.WithGA4MeasurementID(settings.GA4MeasurementID))
	}
	if strings.TrimSpace(settings.SearchConsoleVerification) != "" {
		opts = append(opts, builder.WithSearchConsoleVerification(settings.SearchConsoleVerification))
	}

	if strings.TrimSpace(settings.HeadScripts) != "" {
		opts = append(opts, builder.WithHeadScripts(settings.HeadScripts))
	}

	bodyScripts := strings.TrimSpace(settings.BodyScripts)
	if livechatWidgetEnabled(p.Settings) {
		tag := `<script defer src="/static/js/ui/site-chat-widget.js" data-project="` + html.EscapeString(strings.TrimSpace(projectID)) + `"></script>`
		if bodyScripts != "" {
			bodyScripts = bodyScripts + "\n" + tag
		} else {
			bodyScripts = tag
		}
	}
	if bodyScripts != "" {
		opts = append(opts, builder.WithBodyScripts(bodyScripts))
	}
	return opts
}
