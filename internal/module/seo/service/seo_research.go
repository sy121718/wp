package seoservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

const researchRunListLimit = 20

type researchCallLog struct {
	projectID string
	taskID    int64
	action    string
	next      int
}

func (l *researchCallLog) index() int {
	if l == nil {
		return 0
	}
	index := l.next
	l.next++
	return index
}

type researchParams struct {
	Action   string   `json:"action"`
	Keywords []string `json:"keywords,omitempty"`
	Target   string   `json:"target,omitempty"`
	Country  string   `json:"country"`
	Language string   `json:"language"`
	Device   string   `json:"device,omitempty"`
	Limit    int      `json:"limit"`
}

type dfsResponse struct {
	StatusCode    int       `json:"status_code"`
	StatusMessage string    `json:"status_message"`
	Cost          float64   `json:"cost"`
	Tasks         []dfsTask `json:"tasks"`
	TasksError    int       `json:"tasks_error"`
}

type dfsTask struct {
	ID            string           `json:"id"`
	StatusCode    int              `json:"status_code"`
	StatusMessage string           `json:"status_message"`
	Cost          float64          `json:"cost"`
	Result        []map[string]any `json:"result"`
}

// KeywordsPage 返回关键词研究页的数据。
func (s *Service) KeywordsPage(ctx context.Context, projectID string, id int64) (*seodto.ResearchPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	resp := &seodto.ResearchPageResp{
		Projects: projects, Selected: selected, Actions: researchCatalog,
		Runs: []seodto.ResearchRunRow{}, Limit: 20, Country: "United States", Language: "en",
	}
	for _, a := range resp.Actions {
		if a.NeedsKeywords {
			resp.KeywordActions = append(resp.KeywordActions, a.ID)
		}
		if a.NeedsTarget {
			resp.TargetActions = append(resp.TargetActions, a.ID)
		}
		if a.NeedsDevice {
			resp.DeviceActions = append(resp.DeviceActions, a.ID)
		}
	}
	if id != 0 {
		if id < 0 || selected == "" || selected != projectID {
			return nil, seoenums.Err(seoenums.ErrResearchInvalid)
		}
		task, err := s.m.ResearchTaskByID(ctx, selected, id)
		if err != nil {
			return nil, err
		}
		resp.Result, err = s.savedResearch(ctx, selected, task)
		if err != nil {
			return nil, err
		}
	}
	if selected == "" {
		return resp, nil
	}
	resp.DataForSEOReady = s.dataForSEOReady(ctx)
	runs, err := s.m.ListResearchTasks(ctx, selected, researchRunListLimit)
	if err != nil {
		return nil, err
	}
	for i := range runs {
		resp.Runs = append(resp.Runs, researchRunRowOf(&runs[i]))
	}
	return resp, nil
}

// RunResearch 仅在用户确认且没有近期相同批次时调用付费接口。
func (s *Service) RunResearch(ctx context.Context, req *seodto.ResearchRunReq) (*seodto.ResearchResultResp, error) {
	params, card, err := normalizeResearchRequest(req)
	if err != nil {
		return nil, err
	}
	if req.ConfirmPaid != "1" {
		return nil, seoenums.Err(seoenums.ErrPaidConfirm)
	}
	projectID := strings.TrimSpace(req.Project)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	login, password, err := s.dataForSEOCredentials(ctx)
	if err != nil {
		return nil, err
	}
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	started := s.now()
	task := &seomodel.ResearchTask{
		ProjectID: projectID, Provider: seoenums.ProviderDataForSEO, Action: params.Action, Params: seomodel.RawJSON(rawParams),
		Status: "running", Currency: "USD", StartedAt: started.UTC(),
	}
	saved, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (*seomodel.ResearchTask, error) {
		if err := s.m.LockResearchProviderTx(tx, task.Provider); err != nil {
			return nil, err
		}
		// 只比较实际发往供应商的条件，历史数据中可能含默认设备或无关字段。
		ignored := []string{}
		if !card.NeedsDevice {
			ignored = append(ignored, "device")
		}
		if !card.NeedsKeywords {
			ignored = append(ignored, "keywords")
		}
		if !card.NeedsTarget {
			ignored = append(ignored, "target")
		}
		if card.ID == researchActionKeywordMetrics {
			ignored = append(ignored, "limit")
		}
		found, err := s.m.RecentResearchTaskTx(tx, task, started.Add(-24*time.Hour), ignored)
		if err != nil {
			return nil, err
		}
		if found != nil {
			if researchRunRowOf(found).CanView {
				return found, nil
			}
			if started.Sub(found.StartedAt) < 10*time.Minute {
				return nil, seoenums.Err(seoenums.ErrRepeatHold)
			}
		}
		return nil, s.m.CreateResearchTaskTx(tx, task)
	})
	if err == nil && saved != nil {
		return s.savedResearch(ctx, projectID, saved)
	}
	if err != nil {
		return nil, err
	}
	fileLog := &researchCallLog{projectID: projectID, taskID: task.ID, action: params.Action}
	start := s.now()
	rows, cost, costKnown, providerTaskID, partial, missed, runErr := s.runDataForSEO(ctx, login, password, params, fileLog)
	finished := s.now()
	task.FinishedAt = &finished
	task.DurationMS = int(finished.Sub(start).Milliseconds())
	task.ProviderTaskID = providerTaskID
	if runErr != nil {
		task.Status = "failed"
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			task.Error = "cancelled"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			task.Error = "timeout"
		default:
			task.Error = "provider_failed"
		}
		// 请求取消或超时后原 ctx 已失效，必须脱离取消信号并给短超时以落库终态，避免永久卡在 running。
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if ferr := s.m.FinishResearchTask(persistCtx, projectID, task); ferr != nil {
			logger.Scene("seo.research").With("task", task.ID).With("action", params.Action).Error(ferr, "DataForSEO 失败后落库任务终态失败")
		}
		logger.Scene("seo.research").With("action", params.Action).Error(runErr, "DataForSEO 拉取失败")
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	output, findings := researchOutput(params, rows, partial, missed, costKnown)
	_ = findings
	output.Provenance.ObservedAt = started.Format("2006-01-02 15:04")
	rawResult, err := json.Marshal(output)
	if err != nil {
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		task.Status = "failed"
		task.Error = "marshal_failed"
		if ferr := s.m.FinishResearchTask(persistCtx, projectID, task); ferr != nil {
			logger.Scene("seo.research").With("task", task.ID).With("action", params.Action).Error(ferr, "DataForSEO 序列化失败后落库任务终态失败")
		}
		return nil, err
	}
	task.Result = seomodel.RawJSON(rawResult)
	if costKnown {
		task.Cost = &cost
	}
	task.Status = "completed"
	if output.Status != "complete" {
		task.Status = "partial"
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.m.FinishResearchTask(persistCtx, projectID, task); err != nil {
		return nil, err
	}
	costText := ""
	if costKnown {
		costText = researchCostText(cost)
	}
	return &seodto.ResearchResultResp{
		CanView:   canViewResearch(task),
		ProjectID: projectID, Country: params.Country, Language: params.Language, Device: params.Device, ObservedAt: task.StartedAt.UTC().Format(time.RFC3339),
		RunID: task.ID, Action: params.Action, TitleKey: card.TitleKey,
		TitleFallback: card.TitleFallback, Status: task.Status, Cost: costText,
		CostKnown: costKnown, Currency: task.Currency, DurationMS: task.DurationMS,
		Artifacts: fileLog.next, Output: output,
	}, nil
}

func normalizeResearchRequest(req *seodto.ResearchRunReq) (researchParams, seodto.ResearchActionCard, error) {
	if req == nil {
		return researchParams{}, seodto.ResearchActionCard{}, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	card, ok := researchCardOf(strings.TrimSpace(req.Action))
	if !ok {
		return researchParams{}, seodto.ResearchActionCard{}, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	keywords := splitResearchKeywords(req.Keywords)
	if !card.NeedsKeywords {
		keywords = nil
	}
	if card.NeedsKeywords && len(keywords) == 0 {
		return researchParams{}, seodto.ResearchActionCard{}, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	if len(keywords) > 20 {
		keywords = keywords[:20]
	}
	if card.ID == researchActionSerp && len(keywords) > 5 {
		keywords = keywords[:5]
	}
	target := ""
	if card.NeedsTarget {
		target, ok = researchTarget(req.Target)
		if !ok {
			return researchParams{}, seodto.ResearchActionCard{}, seoenums.Err(seoenums.ErrResearchInvalid)
		}
	}
	country := strings.TrimSpace(req.Country)
	if country == "" {
		country = "United States"
	}
	language := strings.ToLower(strings.TrimSpace(req.Language))
	if language == "" {
		language = "en"
	}
	device := strings.ToLower(strings.TrimSpace(req.Device))
	if !card.NeedsDevice {
		device = ""
	} else if device == "" {
		device = "desktop"
	}
	if card.NeedsDevice && device != "desktop" && device != "mobile" {
		return researchParams{}, seodto.ResearchActionCard{}, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	limit := req.Limit
	if limit <= 0 || card.ID == researchActionKeywordMetrics {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return researchParams{
		Action: card.ID, Keywords: keywords, Target: target,
		Country: country, Language: language, Device: device, Limit: limit,
	}, card, nil
}

func splitResearchKeywords(raw string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, field := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，'
	}) {
		value := strings.Join(strings.Fields(field), " ")
		key := strings.ToLower(value)
		if value == "" || seen[key] || len([]rune(value)) > 200 {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}

func researchTarget(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" {
			return "", false
		}
		return strings.ToLower(parsed.Hostname()), true
	}
	host := strings.TrimSpace(strings.SplitN(raw, "/", 2)[0])
	if host == "" || strings.ContainsAny(host, " \t") {
		return "", false
	}
	return strings.ToLower(host), true
}

// dataForSEOReady 只回答「凭据齐不齐」：页面据此决定要不要先引导去配置。
func (s *Service) dataForSEOReady(ctx context.Context) bool {
	login, password, err := s.dataForSEOCredentials(ctx)
	return err == nil && login != "" && password != ""
}

func (s *Service) dataForSEOCredentials(ctx context.Context) (string, string, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderDataForSEO)
	if err != nil {
		return "", "", err
	}
	if conn == nil {
		return "", "", seoenums.Err(seoenums.ErrNotConnected)
	}
	login, _ := conn.PublicConfig["login"].(string)
	login = strings.TrimSpace(login)
	if login == "" || strings.TrimSpace(conn.CredentialCiphertext) == "" {
		return "", "", seoenums.Err(seoenums.ErrNotConnected)
	}
	plain, err := crypto.Decrypt(conn.CredentialCiphertext, s.cipherSecret)
	if err != nil {
		return "", "", seoenums.Err(seoenums.ErrResearchFail)
	}
	var secret dataForSEOSecret
	if err := json.Unmarshal([]byte(plain), &secret); err != nil || strings.TrimSpace(secret.Password) == "" {
		return "", "", seoenums.Err(seoenums.ErrNotConnected)
	}
	return login, secret.Password, nil
}

func (s *Service) runDataForSEO(ctx context.Context, login, password string, params researchParams, fileLog *researchCallLog) (
	rows []map[string]any, cost float64, costKnown bool, providerTaskID string, partial bool, missed []string, err error) {
	switch params.Action {
	case researchActionKeywordMetrics:
		return s.dfsSingle(ctx, login, password, "v3/dataforseo_labs/google/keyword_overview/live",
			dfsMarketBody(params, map[string]any{"keywords": params.Keywords}), researchActionKeywordMetrics, "", fileLog)
	case researchActionRankedKeywords:
		return s.dfsSingle(ctx, login, password, "v3/dataforseo_labs/google/ranked_keywords/live",
			dfsMarketBody(params, map[string]any{
				"target": params.Target, "limit": params.Limit,
				"order_by": []string{"ranked_serp_element.serp_item.etv,desc"},
			}), researchActionRankedKeywords, "", fileLog)
	case researchActionCompetitors:
		return s.dfsSingle(ctx, login, password, "v3/dataforseo_labs/google/competitors_domain/live",
			dfsMarketBody(params, map[string]any{"target": params.Target, "limit": params.Limit}),
			researchActionCompetitors, "", fileLog)
	case researchActionSerp:
		return s.dfsForKeywords(ctx, login, password, params, "v3/serp/google/organic/live/advanced",
			func(seed string) map[string]any {
				return map[string]any{
					"keyword": seed, "depth": params.Limit, "device": params.Device,
					"location_name": params.Country, "language_code": params.Language,
				}
			}, researchActionSerp, fileLog)
	case researchActionKeywordIdeas:
		return s.dfsForKeywords(ctx, login, password, params, "v3/dataforseo_labs/google/keyword_suggestions/live",
			func(seed string) map[string]any {
				return dfsMarketBody(params, map[string]any{
					"keyword": seed, "include_seed_keyword": true, "limit": params.Limit,
					"order_by": []string{"keyword_info.search_volume,desc"},
				})
			}, researchActionKeywordIdeas, fileLog)
	default:
		return nil, 0, false, "", false, nil, seoenums.Err(seoenums.ErrResearchInvalid)
	}
}

func (s *Service) dfsSingle(ctx context.Context, login, password, path string, body map[string]any,
	action, seed string, fileLog *researchCallLog) ([]map[string]any, float64, bool, string, bool, []string, error) {
	resp, err := s.dfsPost(ctx, login, password, path, []map[string]any{body}, fileLog, seed)
	if err != nil {
		return nil, 0, false, "", false, nil, err
	}
	rows, cost, known, taskID, partial, err := parseDFSResponse(resp, action, seed)
	return rows, cost, known, taskID, partial, nil, err
}

func (s *Service) dfsForKeywords(ctx context.Context, login, password string, params researchParams,
	path string, bodyOf func(string) map[string]any, action string, fileLog *researchCallLog) (
	[]map[string]any, float64, bool, string, bool, []string, error) {
	var rows []map[string]any
	var cost float64
	costKnown := true
	seen := 0
	var providerTaskID string
	partial := false
	missed := make([]string, 0)
	for _, seed := range params.Keywords {
		resp, err := s.dfsPost(ctx, login, password, path, []map[string]any{bodyOf(seed)}, fileLog, seed)
		if err != nil {
			missed = append(missed, seed)
			continue
		}
		seen++
		taskRows, taskCost, known, taskID, taskPartial, err := parseDFSResponse(resp, action, seed)
		if err != nil {
			missed = append(missed, seed)
			continue
		}
		if providerTaskID == "" {
			providerTaskID = taskID
		}
		if !known {
			costKnown = false
		} else {
			cost += taskCost
		}
		partial = partial || taskPartial
		rows = append(rows, taskRows...)
	}
	if seen == 0 {
		return nil, 0, false, providerTaskID, true, missed, seoenums.Err(seoenums.ErrResearchFail)
	}
	if len(missed) > 0 {
		partial = true
	}
	if seen < len(params.Keywords) {
		costKnown = false
	}
	return rows, cost, costKnown, providerTaskID, partial, missed, nil
}

func (s *Service) dfsPost(ctx context.Context, login, password, path string, body []map[string]any,
	fileLog *researchCallLog, label string) (*dfsResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(s.dataForSEOBaseURL, "/") + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+strings.TrimLeft(path, "/"), strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(login, password)
	req.Header.Set("Content-Type", "application/json")
	artifact := &seomodel.ResearchArtifact{
		ProjectID: fileLog.projectID, TaskID: fileLog.taskID, CallIndex: fileLog.index(),
		Action: fileLog.action, Endpoint: path, Label: label, RequestBody: seomodel.RawJSON(raw),
		Currency: "USD", ObservedAt: s.now(),
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		artifact.Error = "transport_error"
		if recordErr := s.recordResearchArtifact(ctx, artifact); recordErr != nil {
			return nil, recordErr
		}
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	defer resp.Body.Close()
	artifact.HTTPStatus = resp.StatusCode
	payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	artifact.ResponseRaw = string(payload)
	if len(payload) > 0 {
		sum := sha256.Sum256(payload)
		artifact.ResponseSHA256 = hex.EncodeToString(sum[:])
	}
	var parsed dfsResponse
	parseErr := json.Unmarshal(payload, &parsed)
	if readErr != nil {
		artifact.Error = "read_error"
		if recordErr := s.recordResearchArtifact(ctx, artifact); recordErr != nil {
			return nil, recordErr
		}
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	if parseErr != nil {
		artifact.Error = "invalid_json"
		if recordErr := s.recordResearchArtifact(ctx, artifact); recordErr != nil {
			return nil, recordErr
		}
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	artifact.ResponseBody = seomodel.RawJSON(payload)
	for i := range parsed.Tasks {
		task := &parsed.Tasks[i]
		if artifact.ProviderTaskID == "" && task.ID != "" {
			artifact.ProviderTaskID = task.ID
		}
		if task.Cost > 0 {
			current := task.Cost
			if artifact.Cost == nil {
				artifact.Cost = &current
			} else {
				sumCost := *artifact.Cost + current
				artifact.Cost = &sumCost
			}
		}
	}
	if recordErr := s.recordResearchArtifact(ctx, artifact); recordErr != nil {
		return nil, recordErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	if parsed.TasksError > 0 || len(parsed.Tasks) == 0 {
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	if parsed.StatusCode != 20000 && parsed.StatusCode != 40102 && parsed.StatusCode != 40106 {
		return nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	return &parsed, nil
}

func (s *Service) recordResearchArtifact(ctx context.Context, artifact *seomodel.ResearchArtifact) error {
	if artifact == nil || artifact.TaskID == 0 {
		return nil
	}
	writeCtx := ctx
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		writeCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
	}
	if err := s.m.RecordResearchArtifact(writeCtx, artifact.ProjectID, artifact); err != nil {
		logger.Scene("seo.research").With("task", artifact.TaskID).Error(err, "原始研究记录落库失败")
		return seoenums.Err(seoenums.ErrResearchFail)
	}
	return nil
}

func parseDFSResponse(resp *dfsResponse, action, seed string) (
	rows []map[string]any, cost float64, costKnown bool, taskID string, partial bool, err error) {
	if resp == nil || len(resp.Tasks) == 0 {
		return nil, 0, false, "", false, seoenums.Err(seoenums.ErrResearchFail)
	}
	costKnown = true
	for i := range resp.Tasks {
		task := &resp.Tasks[i]
		if task.ID != "" && taskID == "" {
			taskID = task.ID
		}
		switch {
		case task.StatusCode == 20000:
		case task.StatusCode == 40102:
			continue
		case task.StatusCode == 40106:
			partial = true
		case task.StatusCode >= 40000:
			return nil, 0, false, taskID, partial, seoenums.Err(seoenums.ErrResearchFail)
		}
		if task.Cost <= 0 {
			costKnown = false
		} else {
			cost += task.Cost
		}
		if len(task.Result) == 0 {
			continue
		}
		items, _ := task.Result[0]["items"].([]any)
		for _, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			row := researchRow(action, item)
			if row == nil {
				continue
			}
			if seed != "" {
				row["seed"] = seed
			}
			rows = append(rows, row)
		}
	}
	return rows, cost, costKnown, taskID, partial, nil
}

func dfsMarketBody(params researchParams, body map[string]any) map[string]any {
	out := make(map[string]any, len(body)+2)
	for k, v := range body {
		out[k] = v
	}
	out["location_name"] = params.Country
	out["language_code"] = params.Language
	return out
}

func researchRow(action string, item map[string]any) map[string]any {
	switch action {
	case researchActionKeywordMetrics:
		return map[string]any{
			"keyword":     dfsText(item, "keyword"),
			"volume":      dfsText(item, "keyword_info", "search_volume"),
			"cpc":         dfsText(item, "keyword_info", "cpc"),
			"competition": dfsText(item, "keyword_info", "competition"),
			"updated":     dfsText(item, "keyword_info", "last_updated_time"),
			"difficulty":  dfsText(item, "keyword_properties", "keyword_difficulty"),
			"intent":      dfsText(item, "search_intent_info", "main_intent"),
		}
	case researchActionRankedKeywords:
		return map[string]any{
			"keyword":  dfsText(item, "keyword_data", "keyword"),
			"position": dfsText(item, "ranked_serp_element", "serp_item", "rank_absolute"),
			"url":      dfsText(item, "ranked_serp_element", "serp_item", "url"),
			"volume":   dfsText(item, "keyword_data", "keyword_info", "search_volume"),
		}
	case researchActionSerp:
		if !strings.EqualFold(dfsText(item, "type"), "organic") {
			return nil
		}
		return map[string]any{
			"position": dfsText(item, "rank_absolute"),
			"title":    dfsText(item, "title"),
			"url":      dfsText(item, "url"),
			"domain":   dfsText(item, "domain"),
		}
	case researchActionCompetitors:
		return map[string]any{
			"domain":           dfsText(item, "domain"),
			"intersections":    dfsText(item, "intersections"),
			"organic_keywords": dfsText(item, "full_domain_metrics", "organic", "count"),
			"organic_etv":      dfsText(item, "full_domain_metrics", "organic", "etv"),
			"avg_position":     dfsText(item, "avg_position"),
		}
	case researchActionKeywordIdeas:
		return map[string]any{
			"keyword":    dfsText(item, "keyword"),
			"volume":     dfsText(item, "keyword_info", "search_volume"),
			"difficulty": dfsText(item, "keyword_properties", "keyword_difficulty"),
			"cpc":        dfsText(item, "keyword_info", "cpc"),
			"intent":     dfsText(item, "search_intent_info", "main_intent"),
		}
	default:
		return nil
	}
}

func dfsValue(value any, path ...string) any {
	current := value
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current, ok = object[key]
		if !ok {
			return nil
		}
	}
	return current
}

func dfsText(value any, path ...string) string {
	raw := dfsValue(value, path...)
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		// 未知对象不应被打印为单元格，否则可能夹带供应商原始字段。
		return ""
	}
}

func researchOutput(params researchParams, rows []map[string]any, partial bool, missed []string, costKnown bool) (seodto.ReportOutput, []seodto.ReportFinding) {
	status := "complete"
	if len(rows) == 0 {
		status = "empty"
	}
	if partial || len(missed) > 0 {
		status = "partial"
	}
	caveats := []seodto.ReportCaveat{
		caveat("kwEstimate", "DataForSEO 数据是第三方估算，可能与 Search Console 或实际排名不同。"),
	}
	if !costKnown {
		caveats = append(caveats, caveat("kwCostUnknown", "提供方没有返回可用费用，费用显示为未知。"))
	}
	if len(rows) == 0 {
		caveats = append(caveats, caveat("kwNoResults", "本次没有返回结果。"))
	}
	if len(missed) > 0 {
		caveats = append(caveats, caveat("kwMissed", "部分关键词没有返回结果。"))
	}
	output := seodto.ReportOutput{
		Status: status,
		Summary: []seodto.ReportMetric{
			reportMetric("kwSumRows", "结果行数", reportNumber(float64(len(rows)))),
			reportMetric("kwSumKeywords", "关键词数", reportNumber(float64(len(params.Keywords)))),
		},
		Tables:  []seodto.ReportTable{researchTable(params.Action, rows)},
		Caveats: mergeCaveats(caveats),
		Provenance: seodto.ReportProvenance{
			Source: "dataforseo", RowCount: len(rows), Partial: partial || len(missed) > 0,
		},
	}
	return output, nil
}

func researchTable(action string, rows []map[string]any) seodto.ReportTable {
	table, keys := researchTableSchema(action)

	out := make([]seodto.ReportRow, 0, len(rows))
	for _, row := range rows {
		cells := make([]seodto.ReportCell, 0, len(keys))
		for _, key := range keys {
			cells = append(cells, reportTextCell(dfsText(row, key)))
		}
		out = append(out, reportRow(cells...))
	}
	table.Rows = out
	return table
}

// researchTableSchema 是供应商指标列和历史只读投影共用的白名单。
func researchTableSchema(action string) (seodto.ReportTable, []string) {
	build := func(titleKey, fallback string, columns []seodto.ReportColumn, keys []string) (seodto.ReportTable, []string) {
		return reportTable(titleKey, fallback, columns, nil), keys
	}
	switch action {
	case researchActionKeywordMetrics:
		return build("kwTblMetrics", "关键词指标",
			[]seodto.ReportColumn{
				reportColumn("kwColKeyword", "关键词"), reportColumn("kwColVolume", "搜索量"),
				reportColumn("kwColCpc", "CPC"), reportColumn("kwColComp", "竞争度"),
				reportColumn("kwColDiff", "难度"), reportColumn("kwColIntent", "意图"), reportColumn("rptColUpdated", "供应商数据更新时间"),
			}, []string{"keyword", "volume", "cpc", "competition", "difficulty", "intent", "updated"})
	case researchActionRankedKeywords:
		return build("kwTblRanked", "排名关键词",
			[]seodto.ReportColumn{
				reportColumn("kwColKeyword", "关键词"), reportColumn("rptColPos", "排名"),
				reportColumn("rptColURL", "URL"), reportColumn("kwColVolume", "搜索量"),
			}, []string{"keyword", "position", "url", "volume"})
	case researchActionSerp:
		return build("kwTblSerp", "SERP 结果",
			[]seodto.ReportColumn{
				reportColumn("rptColPos", "排名"), reportColumn("kwColTitle", "标题"),
				reportColumn("rptColURL", "URL"), reportColumn("kwColDomain", "域名"), reportColumn("kwColSeed", "种子词"),
			}, []string{"position", "title", "url", "domain", "seed"})
	case researchActionCompetitors:
		return build("kwTblComp", "竞品域名",
			[]seodto.ReportColumn{
				reportColumn("kwColDomain", "域名"), reportColumn("kwColShared", "共同关键词"),
				reportColumn("kwColOrganic", "自然关键词"), reportColumn("kwColEtv", "自然流量估算"),
				reportColumn("rptColPos", "平均排名"),
			}, []string{"domain", "intersections", "organic_keywords", "organic_etv", "avg_position"})
	default:
		return build("kwTblIdeas", "关键词建议",
			[]seodto.ReportColumn{
				reportColumn("kwColKeyword", "关键词"), reportColumn("kwColVolume", "搜索量"),
				reportColumn("kwColDiff", "难度"), reportColumn("kwColCpc", "CPC"),
				reportColumn("kwColIntent", "意图"), reportColumn("kwColSeed", "种子词"),
			}, []string{"keyword", "volume", "difficulty", "cpc", "intent", "seed"})
	}
}

func canViewResearch(task *seomodel.ResearchTask) bool {
	return task.ID > 0 && task.ProjectID != "" && (task.Status == "completed" || task.Status == "partial")
}

func researchRunRowOf(task *seomodel.ResearchTask) seodto.ResearchRunRow {
	card, _ := researchCardOf(task.Action)
	row := seodto.ResearchRunRow{
		CanView: canViewResearch(task), ID: task.ID, Action: task.Action, TitleKey: card.TitleKey, TitleFallback: card.TitleFallback,
		Status: task.Status, Currency: task.Currency, StartedAt: task.StartedAt.Format("2006-01-02 15:04"),
		Error: task.Error,
	}
	if task.Cost != nil {
		row.CostKnown = true
		row.Cost = researchCostText(*task.Cost)
	}
	return row
}

func researchCostText(cost float64) string {
	text := fmt.Sprintf("%.6f", cost)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" {
		return "0"
	}
	return text
}
