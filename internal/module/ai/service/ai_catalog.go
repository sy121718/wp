package aiservice

import (
	"cmp"
	"context"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/logger"
)

type builtinProvider struct {
	BaseURL string
	Models  []aidto.ModelEntry
}

var builtinProviders = buildBuiltinProviders()

func buildBuiltinProviders() map[string]builtinProvider {
	out := make(map[string]builtinProvider, len(presetProviders))
	for _, p := range presetProviders {
		out[p.Key] = builtinProvider{BaseURL: p.primaryEndpoint().BaseURL, Models: p.Models}
	}
	return out
}

func BuiltinModels(providerKey string) (models []aidto.ModelEntry, ok bool) {
	p, found := builtinProviders[strings.ToLower(strings.TrimSpace(providerKey))]
	if !found || len(p.Models) == 0 {
		return nil, false
	}
	out := make([]aidto.ModelEntry, 0, len(p.Models))
	for _, m := range p.Models {
		types := make([]string, len(m.InputTypes))
		copy(types, m.InputTypes)
		out = append(out, aidto.ModelEntry{
			ID:              m.ID,
			DisplayName:     m.DisplayName,
			ContextWindow:   m.ContextWindow,
			MaxOutputTokens: m.MaxOutputTokens,
			InputTypes:      types,
		})
	}
	return out, true
}

func BuiltinBaseURL(providerKey string) string {
	p, ok := builtinProviders[strings.ToLower(strings.TrimSpace(providerKey))]
	if !ok {
		return ""
	}
	return p.BaseURL
}

func BuiltinProviderKeys() []string {
	keys := make([]string, 0, len(builtinProviders))
	for k := range builtinProviders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func parseModels(cfg aimodel.JSONMap) []aidto.ModelEntry {
	if len(cfg) == 0 {
		return nil
	}
	raw, ok := cfg["models"]
	if !ok || raw == nil {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]aidto.ModelEntry, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id := jsonString(row["id"])
		if id == "" {
			continue
		}
		entry := aidto.ModelEntry{
			ID:              id,
			DisplayName:     jsonString(row["display_name"]),
			ContextWindow:   jsonInt64(row["context_window"]),
			MaxOutputTokens: jsonInt64(row["max_output_tokens"]),
			InputTypes:      jsonStringSlice(row["input_types"]),
		}
		if entry.DisplayName == "" {
			entry.DisplayName = entry.ID
		}
		entry.InputTypes = normalizeInputTypes(entry.InputTypes)
		out = append(out, entry)
	}
	return out
}

func modelsToConfig(cfg aimodel.JSONMap, models []aidto.ModelEntry) aimodel.JSONMap {
	out := make(aimodel.JSONMap, len(cfg)+1)
	for k, v := range cfg {
		out[k] = v
	}
	rows := make([]map[string]any, 0, len(models))
	for _, m := range models {
		rows = append(rows, map[string]any{
			"id":                m.ID,
			"display_name":      m.DisplayName,
			"context_window":    m.ContextWindow,
			"max_output_tokens": m.MaxOutputTokens,
			"input_types":       m.InputTypes,
		})
	}
	out["models"] = rows
	return out
}

// maxModelIDLen 对齐 ai_session/ai_event/ai_call_log.model_id varchar(120)（BUG-380）。
const maxModelIDLen = 120

func normalizeModels(in []aidto.ModelEntry) ([]aidto.ModelEntry, error) {
	out := make([]aidto.ModelEntry, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, m := range in {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		if utf8.RuneCountInString(id) > maxModelIDLen {
			return nil, aienums.Err(aienums.ErrInvalidParam)
		}
		if _, dup := seen[id]; dup {
			return nil, aienums.Err(aienums.ErrModelIDDuplicated)
		}
		seen[id] = struct{}{}
		name := strings.TrimSpace(m.DisplayName)
		if name == "" {
			name = id
		}
		entry := aidto.ModelEntry{
			ID:              id,
			DisplayName:     name,
			ContextWindow:   m.ContextWindow,
			MaxOutputTokens: m.MaxOutputTokens,
			InputTypes:      normalizeInputTypes(m.InputTypes),
		}
		if entry.ContextWindow < 0 {
			entry.ContextWindow = 0
		}
		if entry.MaxOutputTokens < 0 {
			entry.MaxOutputTokens = 0
		}
		out = append(out, entry)
	}
	return out, nil
}

func normalizeInputTypes(in []string) []string {
	hasText, hasImage := false, false
	for _, t := range in {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case aienums.InputTypeText:
			hasText = true
		case aienums.InputTypeImage:
			hasImage = true
		}
	}
	if !hasText && !hasImage {
		return []string{aienums.InputTypeText}
	}
	out := make([]string, 0, 2)
	if hasText {
		out = append(out, aienums.InputTypeText)
	}
	if hasImage {
		out = append(out, aienums.InputTypeImage)
	}
	return out
}

func mergeCatalog(existing []aidto.ModelEntry, fetched []string) (out []aidto.ModelEntry, added []string) {
	out = make([]aidto.ModelEntry, 0, len(existing)+len(fetched))
	seen := make(map[string]struct{}, len(existing)+len(fetched))
	for _, m := range existing {
		if _, dup := seen[m.ID]; dup {
			continue
		}
		seen[m.ID] = struct{}{}
		out = append(out, m)
	}
	added = make([]string, 0, len(fetched))
	for _, raw := range fetched {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, aidto.ModelEntry{
			ID:          id,
			DisplayName: id,
			InputTypes:  []string{aienums.InputTypeText},
		})
		added = append(added, id)
	}
	return out, added
}

func (s *Service) SaveModels(ctx context.Context, req *aidto.SaveModelsReq) (res *aidto.Provider, err error) {
	if req == nil || req.ProviderID <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	models, nerr := normalizeModels(req.Models)
	if nerr != nil {
		return nil, nerr
	}
	current, err := s.m.FindByID(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	fields := map[string]any{"config_data": modelsToConfig(current.ConfigData, models)}
	if err = s.updateWithVersion(ctx, req.ProviderID, req.Version, fields, req.UpdateBy); err != nil {
		return nil, err
	}
	return s.GetProvider(ctx, req.ProviderID)
}

func (s *Service) RestoreDefaultModels(ctx context.Context, req *aidto.ProviderActionReq) (res *aidto.Provider, err error) {
	if req == nil || req.ProviderID <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	current, err := s.m.FindByID(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	models, ok := BuiltinModels(current.ProviderKey)
	if !ok {
		return nil, ErrNoBuiltinModels
	}
	fields := map[string]any{"config_data": modelsToConfig(current.ConfigData, models)}
	if err = s.updateWithVersion(ctx, req.ProviderID, req.Version, fields, req.UpdateBy); err != nil {
		return nil, err
	}
	return s.GetProvider(ctx, req.ProviderID)
}

func (s *Service) FetchAvailableModels(ctx context.Context, req *aidto.ProviderActionReq) (res *aidto.FetchModelsResult, err error) {
	if req == nil || req.ProviderID <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	current, err := s.m.FindByID(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	ids, perr := s.probeModelIDs(ctx, current)
	if perr != nil {
		return nil, perr
	}
	merged, added := mergeCatalog(parseModels(current.ConfigData), ids)
	fields := map[string]any{"config_data": modelsToConfig(current.ConfigData, merged)}
	if err = s.updateWithVersion(ctx, req.ProviderID, req.Version, fields, req.UpdateBy); err != nil {
		return nil, err
	}
	provider, err := s.GetProvider(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	return &aidto.FetchModelsResult{Provider: provider, Added: added, Fetched: len(ids)}, nil
}

func (s *Service) probeModelIDs(ctx context.Context, current *aimodel.AIProviderEntity) (ids []string, err error) {
	baseURL := strings.TrimSpace(current.BaseURL)
	if baseURL == "" {
		baseURL = BuiltinBaseURL(current.ProviderKey)
	}
	if baseURL == "" {
		return nil, ErrBaseURLRequired
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/models"
	if verr := validateURL(ctx, endpoint); verr != nil {
		return nil, verr
	}
	apiKey, derr := s.decryptSecret(current.APIKeyCipher)
	if derr != nil {
		return nil, derr
	}
	return s.fetchModelIDs(ctx, endpoint, apiKey)
}

func (s *Service) fetchModelIDs(ctx context.Context, endpoint, apiKey string) (ids []string, err error) {
	reqCtx, cancel := context.WithTimeout(ctx, ClientTimeout)
	defer cancel()
	req, rerr := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if rerr != nil {

		return nil, ErrURLMalformed
	}
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, derr := s.client.Do(req)
	if derr != nil {
		logger.Scene("ai").With("endpoint", endpoint).Error(derr, "获取可用模型失败：请求未发出")
		return nil, ErrModelsFetchFailed
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		logger.Scene("ai").With("endpoint", endpoint).With("status", resp.StatusCode).
			Error(aienums.Err(aienums.ErrModelsFetchFailed), "获取可用模型失败：远端非 200")
		return nil, ErrModelsFetchFailed
	}
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, MaxModelsRead))
	if rerr != nil {
		logger.Scene("ai").With("endpoint", endpoint).Error(rerr, "获取可用模型失败：读取响应中断")
		return nil, ErrModelsFetchFailed
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if uerr := json.Unmarshal(body, &payload); uerr != nil {
		logger.Scene("ai").With("endpoint", endpoint).Error(uerr, "获取可用模型失败：响应不是 OpenAI 兼容形状")
		return nil, ErrModelsFetchFailed
	}
	ids = make([]string, 0, len(payload.Data))
	for _, item := range payload.Data {
		if id := strings.TrimSpace(item.ID); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func jsonString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func jsonInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
	}
	return 0
}

func jsonStringSlice(v any) []string {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s := jsonString(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (s *Service) FetchModelCandidates(ctx context.Context, req *aidto.ProviderActionReq) (res *aidto.ModelCandidates, err error) {
	if req == nil || req.ProviderID <= 0 {
		return nil, aienums.Err(aienums.ErrInvalidParam)
	}
	current, err := s.m.FindByID(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrProviderNotFound
	}
	ids, perr := s.probeModelIDs(ctx, current)
	if perr != nil {
		return nil, perr
	}
	provider, err := s.GetProvider(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	existing := make([]string, 0, len(provider.Models))
	for i := range provider.Models {
		existing = append(existing, provider.Models[i].ID)
	}
	return &aidto.ModelCandidates{
		Provider:   provider,
		Candidates: ids,
		Existing:   existing,
		Fetched:    len(ids),
	}, nil
}

// AppendModels 把选中的模型 id 追加进某供应商的目录，并落库。
//
// 这是真正的业务聚合，放 service 而不是 controller：
//   - 去重（已在目录里的跳过）、限流（一次最多 maxModelAppend 个）、
//   - 与「读到的版本号」一起走 SaveModels 的乐观锁，
//   - 「一个都没加」要按业务事实报错，而不是回一个空成功的假象。
//
// req.Models 是调用方勾选的 id 原始列表（可重复、可空白）。返回追加后的 provider 与
// 实际新增条数；新增 0 条返回 ErrNoModelSelected（「你的选择没改变任何东西」）。
func (s *Service) AppendModels(ctx context.Context, providerID, version, updateBy int64, selected []string) (provider *aidto.Provider, added int, err error) {
	if providerID <= 0 {
		return nil, 0, aienums.Err(aienums.ErrInvalidParam)
	}
	ids := normalizeModelIDs(selected)
	if len(ids) == 0 {
		return nil, 0, aienums.Err(aienums.ErrNoModelSelected)
	}
	if len(ids) > MaxModelAppend {
		return nil, 0, aienums.Err(aienums.ErrInvalidParam)
	}
	// GetProvider 找不到时直接回 ErrProviderNotFound（不是 (nil, nil)），
	// 所以这里只需要透传错误，不用再判 nil —— 再判一次会让「不存在」变成 500。
	current, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return nil, 0, err
	}
	have := make(map[string]bool, len(current.Models))
	for i := range current.Models {
		have[current.Models[i].ID] = true
	}
	rows := append([]aidto.ModelEntry{}, current.Models...)
	for _, id := range ids {
		if have[id] {
			continue
		}
		have[id] = true
		rows = append(rows, aidto.ModelEntry{
			ID:          id,
			DisplayName: id,
			InputTypes:  []string{aienums.InputTypeText},
		})
		added++
	}
	if added == 0 {
		// 全都在目录里：这不是失败也不是成功，是「你的选择没改变任何东西」。
		return nil, 0, aienums.Err(aienums.ErrNoModelSelected)
	}
	// 版本号取调用方提交的那个（乐观锁：别人先改过就冲突），不偷偷用刚读到的 current.Version。
	saved, serr := s.SaveModels(ctx, &aidto.SaveModelsReq{
		ProviderID: providerID,
		Version:    version,
		Models:     rows,
		UpdateBy:   updateBy,
	})
	if serr != nil {
		return nil, 0, serr
	}
	return saved, added, nil
}

// MaxModelAppend 是一次批量追加的条数上限。
//
// 这是业务约束（一次点几千个模型不现实，也会把单条 SQL 撑爆），不是界面参数。
const MaxModelAppend = 2000

// normalizeModelIDs 去空白、去重，保持调用方给的顺序。
func normalizeModelIDs(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, v := range raw {
		id := strings.TrimSpace(v)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

type presetEndpoint struct {
	DSHAPI   string
	Protocol string
	BaseURL  string
}

type presetProvider struct {
	Key         string
	DisplayName string
	Endpoints   []presetEndpoint
	Models      []aidto.ModelEntry
}

var (
	inputTextOnly  = []string{aienums.InputTypeText}
	inputTextImage = []string{aienums.InputTypeText, aienums.InputTypeImage}
)

func (p presetProvider) primaryEndpoint() presetEndpoint {
	// 仅把对话引擎已实现的协议作为默认端点，避免多端点预设误选未实现协议（BUG-172/174）。
	for _, want := range []string{
		aienums.ProtocolOpenAIChatCompletions,
		aienums.ProtocolOpenAIResponses,
	} {
		for _, ep := range p.Endpoints {
			if ep.Protocol == want {
				return ep
			}
		}
	}
	for _, ep := range p.Endpoints {
		return presetEndpoint{DSHAPI: ep.DSHAPI, BaseURL: ep.BaseURL}
	}
	return presetEndpoint{}
}

func BuiltinPresets() []aidto.PresetOption {
	out := make([]aidto.PresetOption, 0, len(presetProviders))
	for _, p := range presetProviders {
		ep := p.primaryEndpoint()
		out = append(out, aidto.PresetOption{
			Key:         p.Key,
			DisplayName: p.DisplayName,
			BaseURL:     ep.BaseURL,
			Protocol:    ep.Protocol,
			ModelCount:  len(p.Models),
		})
	}
	slices.SortFunc(out, func(a, b aidto.PresetOption) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

func BuiltinPreset(providerKey string) (opt aidto.PresetOption, ok bool) {
	key := strings.ToLower(strings.TrimSpace(providerKey))
	for _, p := range presetProviders {
		if p.Key != key {
			continue
		}
		ep := p.primaryEndpoint()
		return aidto.PresetOption{
			Key:         p.Key,
			DisplayName: p.DisplayName,
			BaseURL:     ep.BaseURL,
			Protocol:    ep.Protocol,
			ModelCount:  len(p.Models),
		}, true
	}
	return aidto.PresetOption{}, false
}
