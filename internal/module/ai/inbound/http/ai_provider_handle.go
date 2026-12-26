package aihttp

import (
	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
)

const (
	aiProviderCardTemplate = "admin/ai/components/provider_card.html"
)

// Handle 是 AI 供应商与模型目录的控制器：读写入口共用同一份服务契约。
type Handle struct {
	svc aicontract.AIService

	// 会话页、审计页与 MCP 页用的具体服务与目录端口。
	sessions    *aiservice.SessionService
	sessionPort sessionServicePort
	providers   providerLister
	tokens      *aiservice.AccessTokenService
	config      sysconfigcontract.Service
	dir         admincontract.AuthzContextService
}

// AIPagePorts 是 AI 后台页面所需的端口；只在装配页面路由时传。
type AIPagePorts struct {
	Sessions    *aiservice.SessionService
	SessionPort sessionServicePort
	Providers   providerLister
	Tokens      *aiservice.AccessTokenService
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
		h.tokens, h.config, h.dir = d.Tokens, d.Config, d.PermDir
	}
	return h
}

// ListProviders 返回供应商列表。
func (h *Handle) ListProviders(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()

	rows, err := h.svc.ListProviders(ctx)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return map[string]any{"list": rows}, nil
}

// GetProvider 按 id 返回单个供应商。
func (h *Handle) GetProvider(c *web.Ctx) (any, error) {
	query, err := binding.Query[aidto.IDQuery](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}

	ctx := c.Request().Context()

	provider, err := h.svc.GetProvider(ctx, query.ID)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return provider, nil
}

// SaveProvider 保存供应商；已有卡片回卡片片段，新建回统一成功提示。
func (h *Handle) SaveProvider(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.SaveProviderReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	if req.ID != 0 && req.Status != nil && !pageview.CanAccess(c, "/api/ai/provider/status", "POST") {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SaveProvider(c.Request().Context(), req)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	if req.ID == 0 {
		return c.Fragment(aiWriteResultTemplate, map[string]any{"Key": aienums.MsgSaved}), nil
	}
	return c.Fragment(aiProviderCardTemplate, aiProviderCardData(c, *provider)), nil
}

// DeleteProvider 删除供应商并回操作结论片段。
func (h *Handle) DeleteProvider(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.ProviderDeleteReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	if err := h.svc.DeleteProvider(c.Request().Context(), req.ID); err != nil {
		return nil, aiWriteErr(err)
	}
	return c.Fragment(aiWriteResultTemplate, map[string]any{"Key": aienums.MsgDeleted}), nil
}

// SetProviderStatus 启停供应商并回更新后的卡片片段。
func (h *Handle) SetProviderStatus(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.SetStatusReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SetProviderStatus(c.Request().Context(), req)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	return c.Fragment(aiProviderCardTemplate, aiProviderCardData(c, *provider)), nil
}

// ListModels 返回供应商已登记的模型目录。
func (h *Handle) ListModels(c *web.Ctx) (any, error) {
	id, err := bindID(c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}

	ctx := c.Request().Context()

	provider, err := h.svc.GetProvider(ctx, id)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return map[string]any{"providerId": provider.ID, "list": provider.Models}, nil
}

// SaveModels 用 JSON 输入整体替换模型目录并回卡片片段。
func (h *Handle) SaveModels(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.JSON[aidto.SaveModelsReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.SaveModels(c.Request().Context(), req)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	return c.Fragment(aiProviderCardTemplate, aiProviderCardData(c, *provider)), nil
}

// RestoreDefaultModels 恢复内置模型清单并回卡片片段。
func (h *Handle) RestoreDefaultModels(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.ProviderActionReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	req.UpdateBy = userID(c)
	provider, err := h.svc.RestoreDefaultModels(c.Request().Context(), req)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	return c.Fragment(aiProviderCardTemplate, aiProviderCardData(c, *provider)), nil
}

// FetchAvailableModels 探远端可用模型并落库，结果按 JSON 返回。
func (h *Handle) FetchAvailableModels(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[aidto.ProviderActionReq](c)
	if err != nil {
		return nil, err
	}
	req.UpdateBy = userID(c)
	result, err := h.svc.FetchAvailableModels(c.Request().Context(), req)
	if err != nil {
		return nil, aiErrFact(err)
	}
	return web.OKMsg(aienums.MsgModelsFetched, result), nil
}

// ModelCandidates 只探一次远端并回候选清单，不落库。
func (h *Handle) ModelCandidates(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.ProviderActionReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	req.UpdateBy = userID(c)
	ctx := c.Request().Context()
	result, err := h.svc.FetchModelCandidates(ctx, req)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	return map[string]any{
		"Provider":       result.Provider,
		"Candidates":     result.Candidates,
		"Existing":       existingIDSet(result.Existing),
		"CandidateSpecs": result.CandidateSpecs,
	}, nil
}

// LookupModel 按供应商和模型 ID 查询内置官方默认规格，供模型目录编辑时自动补全。
func (h *Handle) LookupModel(c *web.Ctx) (any, error) {
	q, err := binding.Query[aidto.ModelLookupQuery](c)
	if err != nil {
		return nil, aiErrFact(aienums.Err(aienums.ErrInvalidParam))
	}
	spec, found := aiservice.LookupBuiltinModel(q.ProviderKey, q.ModelID)
	if !found {
		return map[string]any{"found": false}, nil
	}
	return map[string]any{"found": true, "model": spec}, nil
}

// AppendModels 把勾选的模型追加进目录，成功后回整张模型目录片段。
func (h *Handle) AppendModels(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Form[aidto.AppendModelsReq](c)
	if err != nil {
		return nil, aiWriteErr(aienums.Err(aienums.ErrInvalidParam))
	}
	ctx := c.Request().Context()
	provider, _, err := h.svc.AppendModels(
		ctx, req.ProviderID, req.Version, userID(c), req.ModelIDs)
	if err != nil {
		return nil, aiWriteErr(err)
	}
	return map[string]any{
		"Models":   providerCardModels(c, *provider),
		"Provider": *provider,
	}, nil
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
	}
}

// aiProviderCardData 用服务端的供应商事实组装一张卡片。
func aiProviderCardData(c *web.Ctx, p aidto.Provider) map[string]any {
	facts := pageview.PageFacts(c)
	return pageview.ViewMap(cardData(aidto.ProviderCardBase{
		CSRFToken: facts.CSRFToken,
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
		"csrf_token":      card["csrf_token"],
	}
}
