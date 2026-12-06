package aihttp

import (
	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/mcp"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	aiProviderCardTemplate   = "admin/ai/components/provider_card.html"
	aiProviderPickerTemplate = "admin/ai/components/provider_picker.html"
	aiModelsAppendedTemplate = "admin/ai/components/ai_models_appended.html"
)

// Handle 是 AI 供应商与模型目录的控制器：读写入口共用同一份服务契约。
type Handle struct {
	svc aicontract.AIService

	// 会话页、审计页与 MCP 页用的具体服务与目录端口。
	sessions    *aiservice.SessionService
	sessionPort sessionServicePort
	providers   providerLister
	tokens      *aiservice.AccessTokenService
	registry    *mcp.Registry
	config sysconfigcontract.Service
	dir    admincontract.AuthzContextService
}

// AIPagePorts 是 AI 后台页面所需的端口；只在装配页面路由时传。
type AIPagePorts struct {
	Sessions    *aiservice.SessionService
	SessionPort sessionServicePort
	Providers   providerLister
	Tokens      *aiservice.AccessTokenService
	Registry    *mcp.Registry
	Config      sysconfigcontract.Service
	PermDir     admincontract.AuthzContextService
}

// NewHandle 构造 AI 控制器。
func NewHandle(svc aicontract.AIService, pages ...AIPagePorts) *Handle {
	// svc 为 nil 时页面读口仍可用：会话页只依赖 sessionPort/providers。
	h := &Handle{svc: svc}
	if len(pages) > 0 {
		d := pages[0]
		h.sessions, h.sessionPort, h.providers = d.Sessions, d.SessionPort, d.Providers
		h.tokens, h.registry, h.config, h.dir = d.Tokens, d.Registry, d.Config, d.PermDir
	}
	return h
}

// ListProviders 返回供应商列表。
func (h *Handle) ListProviders(c *web.Ctx) {
	rows, err := h.svc.ListProviders(c.Request().Context())
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, map[string]any{"list": rows})
}

// GetProvider 按 id 返回单个供应商。
func (h *Handle) GetProvider(c *web.Ctx) {
	query, err := binding.ParseQuery[aidto.IDQuery](c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	provider, err := h.svc.GetProvider(c.Request().Context(), query.ID)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, provider)
}

// SaveProvider 保存供应商；已有卡片回卡片片段，新建回统一成功提示。
func (h *Handle) SaveProvider(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.SaveProviderReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SaveProvider(c.Request().Context(), req)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	if req.ID == 0 {
		aiWriteResult(c, aienums.MsgSaved)
		return
	}
	pageview.RenderFragment(c, aiProviderCardTemplate, aiProviderCardData(c, *provider))
}

// DeleteProvider 删除供应商并回操作结论片段。
func (h *Handle) DeleteProvider(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.ProviderDeleteReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	if err := h.svc.DeleteProvider(c.Request().Context(), req.ID); err != nil {
		aiWriteFail(c, err)
		return
	}
	aiWriteResult(c, aienums.MsgDeleted)
}

// SetProviderStatus 启停供应商并回更新后的卡片片段。
func (h *Handle) SetProviderStatus(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.SetStatusReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SetProviderStatus(c.Request().Context(), req)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiProviderCardTemplate, aiProviderCardData(c, *provider))
}

// ListModels 返回供应商已登记的模型目录。
func (h *Handle) ListModels(c *web.Ctx) {
	id, err := bindID(c)
	if err != nil {
		aiErrExit(c, aienums.Err(aienums.ErrInvalidParam))
		return
	}
	provider, err := h.svc.GetProvider(c.Request().Context(), id)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, map[string]any{"providerId": provider.ID, "list": provider.Models})
}

// SaveModels 用 JSON 输入整体替换模型目录并回卡片片段。
func (h *Handle) SaveModels(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseJSON[aidto.SaveModelsReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SaveModels(c.Request().Context(), req)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiProviderCardTemplate, aiProviderCardData(c, *provider))
}

// RestoreDefaultModels 恢复内置模型清单并回卡片片段。
func (h *Handle) RestoreDefaultModels(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.ProviderActionReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.RestoreDefaultModels(c.Request().Context(), req)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiProviderCardTemplate, aiProviderCardData(c, *provider))
}

// FetchAvailableModels 探远端可用模型并落库，结果按 JSON 返回。
func (h *Handle) FetchAvailableModels(c *web.Ctx) {
	req, err := binding.ParseForm[aidto.ProviderActionReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	req.UpdateBy = userID(c)
	result, err := h.svc.FetchAvailableModels(c.Request().Context(), req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.SuccessWithMessage(c, aienums.MsgModelsFetched, result)
}

// ModelCandidates 只探一次远端并回候选清单，不落库。
func (h *Handle) ModelCandidates(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.ProviderActionReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	req.UpdateBy = userID(c)
	result, err := h.svc.FetchModelCandidates(c.Request().Context(), req)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiProviderPickerTemplate, map[string]any{
		"Provider":   result.Provider,
		"Candidates": result.Candidates,
		"Existing":   existingIDSet(result.Existing),
	})
}

// AppendModels 把勾选的模型追加进目录，成功后回整张模型目录片段。
func (h *Handle) AppendModels(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[aidto.AppendModelsReq](c)
	if err != nil {
		aiWriteBadInput(c)
		return
	}
	provider, _, err := h.svc.AppendModels(
		c.Request().Context(), req.ProviderID, req.Version, userID(c), req.ModelIDs)
	if err != nil {
		aiWriteFail(c, err)
		return
	}
	pageview.RenderFragment(c, aiModelsAppendedTemplate, map[string]any{
		"Models": providerCardModels(c, *provider),
	})
}

// bindID 绑定只读查询串里的 id，非正数按参数错处理。
func bindID(c *web.Ctx) (int64, error) {
	q, err := binding.ParseQuery[aidto.IDQuery](c)
	if err != nil || q.ID <= 0 {
		return 0, aienums.Err(aienums.ErrInvalidParam)
	}
	return q.ID, nil
}

// existingIDSet 把已存在的模型 id 列表转成模板可判定的集合。
func existingIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// builtinProviderKeys 返回内置供应商键，供卡片按内置预设渲染。
func builtinProviderKeys() []string { return aiservice.BuiltinProviderKeys() }

// modelRows 只交模型事实：id / 显示名 / 上下文窗口 / 最大输出 / 输入类型。
func modelRows(models []aidto.ModelEntry) []aidto.ModelRowResp {
	rows := make([]aidto.ModelRowResp, 0, len(models))
	for i := range models {
		types := models[i].InputTypes
		if types == nil {
			types = []string{}
		}
		rows = append(rows, aidto.ModelRowResp{
			ID:              models[i].ID,
			DisplayName:     models[i].DisplayName,
			ContextWindow:   models[i].ContextWindow,
			MaxOutputTokens: models[i].MaxOutputTokens,
			InputTypes:      types,
		})
	}
	return rows
}

// cardData 是一张供应商卡的整页事实。
func cardData(base aidto.ProviderCardBase, provider aidto.Provider, defaultBaseURL string) aidto.ProviderCardResp {
	return aidto.ProviderCardResp{
		Provider:        provider,
		Rows:            modelRows(provider.Models),
		ProtocolOptions: aienums.ProtocolOptions,
		DefaultBaseURL:  defaultBaseURL,
		BuiltinKeys:     builtinProviderKeys(),

		CSRFToken: base.CSRFToken,
		PermSet:   base.PermSet,
		Buttons:   base.Buttons,
	}
}

// aiProviderCardData 用服务端的供应商事实组装一张卡片。
func aiProviderCardData(c *web.Ctx, p aidto.Provider) map[string]any {
	facts := pageview.PageFacts(c)
	return pageview.ViewMap(cardData(aidto.ProviderCardBase{
		CSRFToken: facts.CSRFToken, PermSet: facts.PermSet, Buttons: facts.Buttons,
	}, p, aiservice.BuiltinBaseURL(p.ProviderKey)))
}

// providerCardModels 组装模型目录区需要的字段（与 provider_card.html include 时同形）。
func providerCardModels(c *web.Ctx, p aidto.Provider) map[string]any {
	card := aiProviderCardData(c, p)
	return map[string]any{
		"Provider":        card["Provider"],
		"Rows":            card["Rows"],
		"ProtocolOptions": card["ProtocolOptions"],
		"DefaultBaseURL":  card["DefaultBaseURL"],
		"Buttons":         card["Buttons"],
		"csrf_token":      card["csrf_token"],
		"PermSet":         card["PermSet"],
	}
}
