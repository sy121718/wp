package seoservice

import (
	"context"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
)

// decodeResearch 只解码已完成批次的规范化结果，不读凭据与原始响应。
func decodeResearch(projectID string, task *seomodel.ResearchTask) (*seodto.ResearchResultResp, []string, error) {
	if task == nil || task.ProjectID != projectID || task.Provider != seoenums.ProviderDataForSEO {
		return nil, nil, seoenums.Err(seoenums.ErrReportMissing)
	}
	row := researchRunRowOf(task)
	if !row.CanView {
		return nil, nil, seoenums.Err(seoenums.ErrTaskState)
	}
	var p researchParams
	var output seodto.ReportOutput
	card, ok := researchCardOf(task.Action)
	if !ok || json.Unmarshal(task.Params, &p) != nil || p.Action != task.Action || json.Unmarshal(task.Result, &output) != nil || len(output.Tables) != 1 {
		return nil, nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	if !card.NeedsDevice {
		p.Device = ""
	}
	schema, keys := researchTableSchema(task.Action)
	table := output.Tables[0]
	// 供应商更新时间和 SERP 对应种子词为可选列，历史批次可能未返回该值。
	if (task.Action == researchActionKeywordMetrics || task.Action == researchActionSerp) && len(table.Columns) == len(keys)-1 {
		keys = keys[:len(keys)-1]
	}
	if len(table.Columns) != len(keys) {
		return nil, nil, seoenums.Err(seoenums.ErrResearchFail)
	}
	for i, c := range table.Columns {
		if c.LabelKey != schema.Columns[i].LabelKey {
			return nil, nil, seoenums.Err(seoenums.ErrResearchFail)
		}
	}
	return &seodto.ResearchResultResp{CanView: row.CanView, ProjectID: projectID, Reused: true, Country: p.Country, Language: p.Language, Device: p.Device, ObservedAt: task.StartedAt.UTC().Format(time.RFC3339),
		RunID: row.ID, Action: row.Action, TitleKey: row.TitleKey, TitleFallback: row.TitleFallback, Status: row.Status, Cost: row.Cost, CostKnown: row.CostKnown, Currency: row.Currency, DurationMS: task.DurationMS, Output: output}, keys, nil
}

func (s *Service) savedResearch(ctx context.Context, projectID string, task *seomodel.ResearchTask) (*seodto.ResearchResultResp, error) {
	result, _, err := decodeResearch(projectID, task)
	if err != nil {
		return nil, err
	}
	count, err := s.m.CountResearchArtifacts(ctx, projectID, task.ID)
	if err != nil {
		return nil, err
	}
	result.Artifacts = int(count)
	return result, nil
}

// OpenAPIResearch 仅返回工程级已保存的研究指标。缺少明确 ID 时仅选最新完整批次。
func (s *Service) OpenAPIResearch(ctx context.Context, q *seodto.OpenAPIResearchQuery) (*seodto.OpenAPIResearchResp, error) {
	if q == nil || !isValidUUID(q.ProjectID) || q.ID != nil && *q.ID <= 0 {
		return nil, seoenums.Err(seoenums.ErrResearchInvalid)
	}
	if q.SiteID != "" {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	var task *seomodel.ResearchTask
	var err error
	if q.ID == nil {
		task, err = s.m.LatestCompletedResearch(ctx, q.ProjectID, seoenums.ProviderDataForSEO)
	} else {
		task, err = s.m.ResearchTaskByID(ctx, q.ProjectID, *q.ID)
	}
	if err != nil {
		return nil, err
	}
	result, keys, err := decodeResearch(q.ProjectID, task)
	if err != nil {
		return nil, err
	}
	rows := result.Output.Tables[0].Rows
	resp := &seodto.OpenAPIResearchResp{ID: result.RunID, ProjectID: result.ProjectID, Action: result.Action, Status: result.Status, Country: result.Country, Language: result.Language, Device: result.Device, ObservedAt: result.ObservedAt, Cost: result.Cost, CostKnown: result.CostKnown, Currency: result.Currency, Total: len(rows), Rows: []map[string]string{}}
	remaining := 7000
	for _, r := range rows {
		if len(resp.Rows) >= 20 {
			resp.Truncated = true
			break
		}
		if len(r.Cells) != len(keys) {
			return nil, seoenums.Err(seoenums.ErrResearchFail)
		}
		entry := make(map[string]string, len(keys))
		for i, key := range keys {
			v := strings.TrimSpace(r.Cells[i].Text)
			if v == "" || strings.HasPrefix(v, "map[") {
				continue
			}
			switch key {
			case "volume", "difficulty", "cpc", "competition", "position", "intersections", "organic_keywords", "organic_etv", "avg_position":
				n, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
					continue
				}
			case "domain":
				if strings.ContainsAny(v, "/:?#@ ") {
					continue
				}
			case "url":
				parsed, err := url.Parse(v)
				if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
					continue
				}
				v = parsed.Scheme + "://" + parsed.Host + parsed.EscapedPath()
			}
			if runes := []rune(v); len(runes) > 200 {
				v = string(runes[:200])
				resp.Truncated = true
			}
			entry[key] = v
		}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		remaining -= len(encoded) + 1
		if remaining < 0 {
			resp.Truncated = true
			break
		}
		resp.Rows = append(resp.Rows, entry)
	}
	return resp, nil
}
