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

var (
	builtinProviders       = buildBuiltinProviders()
	builtinModelExactIndex = buildBuiltinModelIndexes()
)

type builtinModelIndexes struct {
	byProviderExact map[string]map[string]aidto.ModelEntry
	byProviderShort map[string]map[string]aidto.ModelEntry
	globalExact     map[string]aidto.ModelEntry
	globalShort     map[string]aidto.ModelEntry
}

// 官方直连供应商优先顺序：全局查不到同源时，优先采信厂商一手参数而非聚合站。
var officialDirectProviderOrder = []string{
	"openai", "anthropic", "google", "deepseek", "xai",
	"moonshotai", "moonshotai-cn", "zai", "zai-coding-cn",
	"qwen-token-plan", "qwen-token-plan-cn", "qwen-token-plan-individual",
	"minimax", "minimax-cn", "mistral", "meta", "xiaomi",
}

// 常见历史/兼容别名兜底（不写入 presetProviders，保持 41 家 / 1,495 条官方快照计数不变）。
var legacyModelSpecAliases = map[string]aidto.ModelEntry{
	"deepseek-chat":     {ID: "deepseek-chat", DisplayName: "DeepSeek Chat", ContextWindow: 128000, MaxOutputTokens: 8192, InputTypes: []string{aienums.InputTypeText}},
	"deepseek-reasoner": {ID: "deepseek-reasoner", DisplayName: "DeepSeek Reasoner", ContextWindow: 128000, MaxOutputTokens: 65536, InputTypes: []string{aienums.InputTypeText}},
}

func cloneModelEntry(m aidto.ModelEntry) aidto.ModelEntry {
	types := make([]string, len(m.InputTypes))
	copy(types, m.InputTypes)
	if len(types) == 0 {
		types = []string{aienums.InputTypeText}
	}
	m.InputTypes = types
	return m
}

func shortModelKey(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.LastIndex(s, "/"); idx >= 0 && idx+1 < len(s) {
		return s[idx+1:]
	}
	return s
}

func buildBuiltinModelIndexes() builtinModelIndexes {
	idx := builtinModelIndexes{
		byProviderExact: make(map[string]map[string]aidto.ModelEntry, len(presetProviders)),
		byProviderShort: make(map[string]map[string]aidto.ModelEntry, len(presetProviders)),
		globalExact:     make(map[string]aidto.ModelEntry, 2048),
		globalShort:     make(map[string]aidto.ModelEntry, 1024),
	}
	register := func(p presetProvider) {
		exactMap := make(map[string]aidto.ModelEntry, len(p.Models))
		shortMap := make(map[string]aidto.ModelEntry, len(p.Models))
		for _, m := range p.Models {
			k := strings.ToLower(strings.TrimSpace(m.ID))
			if k == "" {
				continue
			}
			sk := shortModelKey(k)
			cp := cloneModelEntry(m)
			if _, ok := exactMap[k]; !ok {
				exactMap[k] = cp
			}
			if _, ok := shortMap[sk]; !ok {
				shortMap[sk] = cp
			}
			if _, ok := idx.globalExact[k]; !ok {
				idx.globalExact[k] = cp
			}
			if _, ok := idx.globalShort[sk]; !ok {
				idx.globalShort[sk] = cp
			}
		}
		idx.byProviderExact[p.Key] = exactMap
		idx.byProviderShort[p.Key] = shortMap
	}

	byKey := make(map[string]presetProvider, len(presetProviders))
	seen := make(map[string]bool, len(presetProviders))
	for _, p := range presetProviders {
		byKey[p.Key] = p
	}
	for _, k := range officialDirectProviderOrder {
		if p, ok := byKey[k]; ok {
			register(p)
			seen[k] = true
		}
	}
	for _, p := range presetProviders {
		if !seen[p.Key] {
			register(p)
		}
	}
	return idx
}

// LookupBuiltinModel 按「同供应商精确 → 同供应商短名 → 官方直连全局精确 → 全局短名 → 历史别名」
// 查找内置官方模型规格，返回深拷贝且保留调用方原始 modelID。
func LookupBuiltinModel(providerKey, modelID string) (aidto.ModelEntry, bool) {
	origID := strings.TrimSpace(modelID)
	if origID == "" {
		return aidto.ModelEntry{}, false
	}
	pk := strings.ToLower(strings.TrimSpace(providerKey))
	mk := strings.ToLower(origID)
	sk := shortModelKey(mk)

	found := false
	var hit aidto.ModelEntry
	if pk != "" {
		if m, ok := builtinModelExactIndex.byProviderExact[pk][mk]; ok {
			hit, found = m, true
		} else if m, ok := builtinModelExactIndex.byProviderShort[pk][sk]; ok {
			hit, found = m, true
		}
	}
	if !found {
		if m, ok := builtinModelExactIndex.globalExact[mk]; ok {
			hit, found = m, true
		} else if m, ok := builtinModelExactIndex.globalShort[sk]; ok {
			hit, found = m, true
		}
	}
	if !found {
		if m, ok := legacyModelSpecAliases[mk]; ok {
			hit, found = m, true
		} else if m, ok := legacyModelSpecAliases[sk]; ok {
			hit, found = m, true
		}
	}
	if !found {
		return aidto.ModelEntry{}, false
	}
	out := cloneModelEntry(hit)
	out.ID = origID
	return out, true
}

func resolveBuiltinModelEntry(providerKey, modelID string) aidto.ModelEntry {
	id := strings.TrimSpace(modelID)
	if spec, ok := LookupBuiltinModel(providerKey, id); ok {
		return spec
	}
	return aidto.ModelEntry{
		ID:          id,
		DisplayName: id,
		InputTypes:  []string{aienums.InputTypeText},
	}
}

func enrichModelEntry(providerKey string, m aidto.ModelEntry, remote *aidto.ModelEntry) aidto.ModelEntry {
	id := strings.TrimSpace(m.ID)
	m.ID = id
	spec, hasSpec := LookupBuiltinModel(providerKey, id)
	hasDisplay := strings.TrimSpace(m.DisplayName) != "" && strings.TrimSpace(m.DisplayName) != id
	hasExplicitImage := slices.Contains(m.InputTypes, aienums.InputTypeImage)
	onlyBlankMeta := m.ContextWindow == 0 && m.MaxOutputTokens == 0

	applyFallback := func(fb aidto.ModelEntry) {
		if !hasDisplay && strings.TrimSpace(fb.DisplayName) != "" {
			m.DisplayName = fb.DisplayName
			hasDisplay = strings.TrimSpace(m.DisplayName) != id
		}
		if m.ContextWindow <= 0 && fb.ContextWindow > 0 {
			m.ContextWindow = fb.ContextWindow
		}
		if m.MaxOutputTokens <= 0 && fb.MaxOutputTokens > 0 {
			m.MaxOutputTokens = fb.MaxOutputTokens
		}
		if !hasExplicitImage && onlyBlankMeta && len(fb.InputTypes) > 0 {
			m.InputTypes = append([]string(nil), fb.InputTypes...)
			hasExplicitImage = slices.Contains(m.InputTypes, aienums.InputTypeImage)
		}
	}

	if hasSpec {
		applyFallback(spec)
	}
	if remote != nil {
		applyFallback(*remote)
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		m.DisplayName = id
	}
	m.InputTypes = normalizeInputTypes(m.InputTypes)
	return m
}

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
	// 用 []any 保持与 Postgres jsonb 回读形状一致，避免 Create 后内存直转 providerOf 时 parseModels 读空。
	rows := make([]any, 0, len(models))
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
	remote := make([]aidto.ModelEntry, 0, len(fetched))
	for _, id := range fetched {
		remote = append(remote, aidto.ModelEntry{ID: id})
	}
	return mergeCatalogWithSpecs("", existing, remote)
}

func mergeCatalogWithSpecs(providerKey string, existing []aidto.ModelEntry, fetched []aidto.ModelEntry) (out []aidto.ModelEntry, added []string) {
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
		id := strings.TrimSpace(raw.ID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		rCopy := raw
		entry := enrichModelEntry(providerKey, aidto.ModelEntry{ID: id}, &rCopy)
		out = append(out, entry)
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
	// 对用户只填了模型 ID、上下文与最大输出均为 0 的空白行，自动补齐内置官方参数；已有非零值绝不覆盖。
	for i := range models {
		if models[i].ContextWindow == 0 && models[i].MaxOutputTokens == 0 {
			models[i] = enrichModelEntry(current.ProviderKey, models[i], nil)
		}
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
	remoteModels, perr := s.probeRemoteModels(ctx, current)
	if perr != nil {
		return nil, perr
	}
	merged, added := mergeCatalogWithSpecs(current.ProviderKey, parseModels(current.ConfigData), remoteModels)
	fields := map[string]any{"config_data": modelsToConfig(current.ConfigData, merged)}
	if err = s.updateWithVersion(ctx, req.ProviderID, req.Version, fields, req.UpdateBy); err != nil {
		return nil, err
	}
	provider, err := s.GetProvider(ctx, req.ProviderID)
	if err != nil {
		return nil, err
	}
	return &aidto.FetchModelsResult{Provider: provider, Added: added, Fetched: len(remoteModels)}, nil
}

func (s *Service) probeRemoteModels(ctx context.Context, current *aimodel.AIProviderEntity) ([]aidto.ModelEntry, error) {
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
	return s.fetchRemoteModels(ctx, endpoint, apiKey)
}

func (s *Service) fetchRemoteModels(ctx context.Context, endpoint, apiKey string) ([]aidto.ModelEntry, error) {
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
		Data []map[string]any `json:"data"`
	}
	if uerr := json.Unmarshal(body, &payload); uerr != nil {
		logger.Scene("ai").With("endpoint", endpoint).Error(uerr, "获取可用模型失败：响应不是 OpenAI 兼容形状")
		return nil, ErrModelsFetchFailed
	}
	out := make([]aidto.ModelEntry, 0, len(payload.Data))
	for _, item := range payload.Data {
		id := jsonString(item["id"])
		if id == "" {
			continue
		}
		out = append(out, parseRemoteModelMeta(id, item))
	}
	return out, nil
}

func parseRemoteModelMeta(id string, obj map[string]any) aidto.ModelEntry {
	entry := aidto.ModelEntry{ID: id}
	if name := firstNonEmptyString(obj, "display_name", "name"); name != "" {
		entry.DisplayName = name
	}
	ctxWin := firstPositiveInt(obj, "context_length", "context_window", "input_token_limit", "max_model_len")
	maxOut := firstPositiveInt(obj, "max_output_tokens", "max_completion_tokens", "output_token_limit")
	if tp, ok := obj["top_provider"].(map[string]any); ok {
		if ctxWin <= 0 {
			ctxWin = firstPositiveInt(tp, "context_length", "context_window")
		}
		if maxOut <= 0 {
			maxOut = firstPositiveInt(tp, "max_completion_tokens", "max_output_tokens")
		}
	}
	entry.ContextWindow = ctxWin
	entry.MaxOutputTokens = maxOut

	var mods []string
	mods = append(mods, jsonStringSlice(obj["input_types"])...)
	mods = append(mods, jsonStringSlice(obj["input_modalities"])...)
	if arch, ok := obj["architecture"].(map[string]any); ok {
		mods = append(mods, jsonStringSlice(arch["input_modalities"])...)
	}
	if modalities, ok := obj["modalities"].(map[string]any); ok {
		mods = append(mods, jsonStringSlice(modalities["input"])...)
	}
	hasImage := false
	for _, m := range mods {
		lm := strings.ToLower(m)
		if lm == aienums.InputTypeImage || lm == "vision" {
			hasImage = true
			break
		}
	}
	if hasImage {
		entry.InputTypes = []string{aienums.InputTypeText, aienums.InputTypeImage}
	}
	return entry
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
	if strs, ok := v.([]string); ok {
		out := make([]string, 0, len(strs))
		for _, s := range strs {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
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
	remoteModels, perr := s.probeRemoteModels(ctx, current)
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
	ids := make([]string, 0, len(remoteModels))
	specs := make(map[string]aidto.ModelEntry, len(remoteModels))
	for _, rm := range remoteModels {
		ids = append(ids, rm.ID)
		rCopy := rm
		resolved := enrichModelEntry(current.ProviderKey, aidto.ModelEntry{ID: rm.ID}, &rCopy)
		if resolved.ContextWindow > 0 || resolved.MaxOutputTokens > 0 || slices.Contains(resolved.InputTypes, aienums.InputTypeImage) {
			specs[rm.ID] = resolved
		}
	}
	return &aidto.ModelCandidates{
		Provider:       provider,
		Candidates:     ids,
		Existing:       existing,
		CandidateSpecs: specs,
		Fetched:        len(ids),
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
		rows = append(rows, resolveBuiltinModelEntry(current.ProviderKey, id))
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
