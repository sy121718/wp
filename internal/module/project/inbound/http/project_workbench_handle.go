package projecthttp

import (
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type workbenchPanelHandle struct {
	projects projectcontract.ProjectService
}

// WorkbenchSettingsPanel 是复杂编辑器面板：输入是明确 JSON 对象（整份编辑器文档），
// 输出是 HTML 片段。用显式 JSON 绑定声明唯一输入协议，不按 Content-Type 自动选择。
func WorkbenchSettingsPanel(c *web.Ctx) (any, error) {
	return (&workbenchPanelHandle{}).SettingsPanel(c)
}

func (h *workbenchPanelHandle) SettingsPanel(c *web.Ctx) (any, error) {
	// 原生 JSON 绑定：面板只收 application/json，不按 Content-Type 自动选择。
	req, err := binding.JSON[projectdto.SettingsPanelReq](c)
	if err != nil {
		return nil, err
	}
	return projectservice.WorkbenchSettings(c.Request().Context(), h.projects, *req)
}

func WorkbenchSeoScorePanel(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.SeoScorePanelReq](c)
	if err != nil {
		return nil, err
	}
	return projectservice.WorkbenchScore(*req, response.RequestLanguage(c)), nil
}

func WorkbenchGlobalPanel(c *web.Ctx) (any, error) {
	req, err := binding.JSON[projectdto.GlobalPanelReq](c)
	if err != nil {
		return nil, err
	}
	return projectservice.WorkbenchGlobal(*req)
}
