package aiservice

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/httpclient/reference"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/web/safepath"
	"golang.org/x/image/draw"
	"gorm.io/gorm"
)

const replicaMaxSize = 12 << 20
const replicaPageRoute = "/api/v1/pages"

var replicaSlots = make(chan struct{}, 2)

func readReplicaFile(files []*multipart.FileHeader, remaining int) ([]byte, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if len(files) != 1 || files[0] == nil || files[0].Size <= 0 {
		return nil, aienums.Err(aienums.ErrReplicaInput)
	}
	file := files[0]
	switch strings.ToLower(path.Ext(file.Filename)) {
	case ".html", ".htm", ".mhtml", ".mht":
	default:
		return nil, aienums.Err(aienums.ErrReplicaInput)
	}
	if file.Size > int64(remaining) {
		return nil, documentTooLarge()
	}
	reader, err := file.Open()
	if err != nil {
		return nil, aienums.Err(aienums.ErrReplicaInput)
	}
	raw, err := io.ReadAll(io.LimitReader(reader, int64(remaining)+1))
	if errors.Join(err, reader.Close()) != nil || int64(len(raw)) != file.Size {
		return nil, aienums.Err(aienums.ErrReplicaInput)
	}
	return raw, nil
}

func replicaThumbnail(raw []byte) (string, error) {
	source, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", aienums.Err(aienums.ErrReplicaDiff)
	}
	b := source.Bounds()
	w := min(640, b.Dx())
	preview := image.NewRGBA(image.Rect(0, 0, w, max(1, b.Dy()*w/b.Dx())))
	draw.ApproxBiLinear.Scale(preview, preview.Bounds(), source, b, draw.Src, nil)
	var out bytes.Buffer
	if err = jpeg.Encode(&out, preview, &jpeg.Options{Quality: 82}); err != nil {
		return "", aienums.Err(aienums.ErrReplicaDiff)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

func replicaComparison(original reference.Viewport, before, after reference.Difference) (aidto.ReplicaComparison, error) {
	result := aidto.ReplicaComparison{InitialError: before.MeanError, MeanError: after.MeanError, ChangedPct: after.ChangedPct}
	var err error
	if result.OriginalPreview, err = replicaThumbnail(original.PNG); err != nil {
		return result, err
	}
	result.DraftPreview, err = replicaThumbnail(after.Candidate.PNG)
	return result, err
}

// 复用本人短期令牌、已注册路由及页面预演。禁止将 full 作为跳过确认的依据。
func (p *OpenAPIToolProvider) previewReplica(ctx context.Context, uid int64, req *aidto.WorkbenchReplicaReq, doc []byte) (PendingCreateInput, parsedDryRunInfo, error) {
	in := PendingCreateInput{UserID: uid, ProjectID: req.ProjectID, SiteID: req.SiteID, Method: http.MethodPost, Path: replicaPageRoute}
	bad := aienums.Err(aienums.ErrReplicaDraft)
	var info parsedDryRunInfo
	body := map[string]any{"projectId": req.ProjectID, "siteId": req.SiteID, "draftPath": req.Path, "kind": "home", "contentTargetType": "none", "draftDocument": json.RawMessage(doc)}
	args := callAPIArgs{ProjectID: req.ProjectID, Body: body}
	q := map[string]any{}
	rt, ok := p.lookupRoute(in.Method, in.Path)
	if !ok || !rt.Meta.SupportsDryRun || !p.bindWorkspaceScope(overviewScope{uid, req.ProjectID, req.SiteID}, in.Method, in.Path, &args, q) {
		return in, info, enums.AuthError(enums.ErrPermissionDenied)
	}
	raw, err := json.MarshalSign(body)
	if err != nil {
		return in, info, bad
	}
	status, resp, err := p.dispatchInProcess(ctx, uid, req.ProjectID, in.Method, buildURLWithQuery(in.Path, q, true), raw)
	if err != nil {
		return in, info, err
	}
	if status == 403 || status == 401 {
		return in, info, enums.AuthError(enums.ErrPermissionDenied)
	}
	info, ok = extractDryRunInfo(resp, in.Method, in.Path)
	diff, _ := info.DiffPreview.(map[string]any)
	site, _ := diff["siteId"].(string)
	if status != 200 || !ok || info.WouldAffectCount != 1 || diff["valid"] != true || diff["kind"] != "home" || diff["projectId"] != req.ProjectID || diff["draftPath"] != req.Path || site == "" || req.SiteID != "" && site != req.SiteID {
		return in, info, bad
	}
	// 固定实际默认站点，确认前即使管理员切换默认站点也不会写到其他站点。
	in.SiteID, body["siteId"] = site, site
	in.BodyJSON, err = json.MarshalSign(body)
	if err != nil {
		return in, info, bad
	}
	in.QueryJSON = mustRawJSON(q)
	in.DryRunSummary = mustRawJSON(info)
	return in, info, nil
}

func (s *TaskService) compareReplica(ctx context.Context, req *aidto.WorkbenchReplicaReq, src *reference.CaptureResult, raw []byte) (*reference.Comparison, error) {
	html, err := s.assistant.pages.DraftPreview.CompileDraftPreview(ctx, raw, req.ProjectID, req.SiteID, req.Path, "")
	if err != nil {
		return nil, aienums.Err(aienums.ErrReplicaDraft)
	}
	comp, err := reference.Compare(ctx, src, string(html), "")
	if err != nil || comp == nil {
		return nil, aienums.Err(aienums.ErrReplicaDiff)
	}
	return comp, nil
}

// Replica 只保留转成可编辑节点后的待确认请求与来源元数据。采集、编译和图片差分在事务外完成。
func (s *TaskService) Replica(ctx context.Context, uid int64, req *aidto.WorkbenchReplicaReq, p *OpenAPIToolProvider) (*aidto.WorkbenchReplicaResp, error) {
	if req == nil || uid <= 0 || NormalizeExecutionMode(req.ExecutionMode) == ExecModeReadOnly || toolExecutionModeFromContext(ctx) == ExecModeReadOnly {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	if s == nil || s.assistant == nil || s.assistant.pages.DraftPreview == nil || p == nil || p.pending == nil {
		return nil, ErrSessionChatUnavailable
	}
	target, err := publish.NormalizeURL(req.Path)
	if err != nil || !safepath.IsSameOriginPath(req.Path) || strings.TrimSpace(req.ProjectID) == "" || replicaURL(req.URL) == "" || strings.ContainsAny(req.URL, "?#") || len(req.MobileSnapshot) > 0 && len(req.Snapshot) == 0 {
		return nil, aienums.Err(aienums.ErrReplicaInput)
	}
	req.Path = target
	scope, err := s.assistant.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return nil, err
	}
	if !scope.ListSites || s.assistant.pages.CanAccess == nil {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	allowed, err := s.assistant.pages.CanAccess(ctx, uid, "/api/page/create", http.MethodPost)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	link, err := s.assistant.browser.open(ctx, overviewScope{uid, req.ProjectID, req.SiteID}, req.BrowserKey, true)
	if err != nil {
		return nil, err
	}
	defer link.close()
	ctx = reference.WithRenderer(ctx, func(renderCtx context.Context, html string, width, height, limit int) ([]byte, error) {
		return link.exchange(renderCtx, aidto.BrowserJobResp{Action: "render", HTML: html, Width: width, Height: height, Limit: limit})
	})
	select {
	case replicaSlots <- struct{}{}:
		defer func() { <-replicaSlots }()
	case <-ctx.Done():
		return nil, aienums.Err(aienums.ErrReplicaRead)
	}
	desktop, err := readReplicaFile(req.Snapshot, replicaMaxSize)
	if err != nil {
		return nil, err
	}
	mobile, err := readReplicaFile(req.MobileSnapshot, replicaMaxSize-len(desktop))
	if err != nil {
		return nil, err
	}
	src, err := reference.CapturePair(ctx, req.URL, desktop, mobile)
	if !link.active() {
		return nil, browserMissing
	}
	if err != nil || src == nil {
		if len(desktop) > 0 {
			return nil, aienums.Err(aienums.ErrReplicaInput)
		}
		return nil, aienums.Err(aienums.ErrReplicaRead)
	}
	doc, count, err := replicaDocument(src, nil)
	if err != nil {
		return nil, err
	}
	pending, info, err := p.previewReplica(ctx, uid, req, doc)
	if err != nil {
		return nil, err
	}
	req.SiteID = pending.SiteID
	link.bindResolvedSite(pending.SiteID)
	if err = s.assistant.ValidateWorkbenchScope(ctx, uid, req.ProjectID, req.SiteID); err != nil {
		return nil, err
	}
	first, err := s.compareReplica(ctx, req, src, doc)
	if !link.active() {
		return nil, browserMissing
	}
	if err != nil {
		return nil, err
	}
	best := first
	out := &aidto.WorkbenchReplicaResp{Sections: count, Limitations: append([]string{}, src.Warnings...), Corrections: []string{}}
	revised, _, err := replicaDocument(src, first)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(doc, revised) {
		candidate, e := s.compareReplica(ctx, req, src, revised)
		if !link.active() {
			return nil, browserMissing
		}
		switch {
		case e != nil:
			out.Limitations = append(out.Limitations, "revisionFailed")
		case betterReplica(first, candidate):
			next, nextInfo, e := p.previewReplica(ctx, uid, req, revised)
			if e != nil {
				return nil, e
			}
			pending, info, best = next, nextInfo, candidate
			out.Corrections = append(out.Corrections, "resized")
		default:
			out.Limitations = append(out.Limitations, "keptFirst")
		}
	}
	if (best.Desktop.Candidate.Height > best.Desktop.Candidate.CapturedHeight || best.Mobile.Candidate.Height > best.Mobile.Candidate.CapturedHeight) && !slices.Contains(out.Limitations, "clipped") {
		out.Limitations = append(out.Limitations, "clipped")
	}
	if out.Desktop, err = replicaComparison(src.Desktop, first.Desktop, best.Desktop); err != nil {
		return nil, err
	}
	if out.Mobile, err = replicaComparison(src.Mobile, first.Mobile, best.Mobile); err != nil {
		return nil, err
	}
	if err = s.assistant.ValidateWorkbenchScope(ctx, uid, req.ProjectID, req.SiteID); err != nil {
		return nil, err
	}
	out.Summary = info.Summary
	source := mustRawJSON(map[string]any{"source": req.URL, "mode": src.Mode, "sections": count, "desktopError": best.Desktop.MeanError, "mobileError": best.Mobile.MeanError})
	return database.WithTx(ctx, s.model.DB(), func(tx *gorm.DB) (*aidto.WorkbenchReplicaResp, error) {
		task, err := s.createTaskTx(tx, uid, &aidto.TaskCreateReq{ProjectID: req.ProjectID, SiteID: req.SiteID, SourceEntry: "replica", SourceContext: source, Goal: req.Path}, DefaultTaskBudgetConfig())
		if err != nil {
			return nil, err
		}
		pending.TaskID, pending.StepUID = task.ID, task.ActiveRunID
		row, err := p.pending.createPendingTx(ctx, tx, pending)
		if err != nil {
			return nil, err
		}
		ent, err := s.model.GetForUpdateTx(tx, task.ID)
		if err != nil {
			return nil, err
		}
		if err = s.markTurnOutcomeTx(ctx, tx, ent, uid, TaskStatusWaitingConfirm, info.Summary); err != nil {
			return nil, err
		}
		out.TaskID = task.ID
		out.ActionConfirm = actionConfirmCard(row, info)
		return out, nil
	})
}
