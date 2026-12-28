package mediaservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/google/uuid"
	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"gorm.io/gorm"
	"image"
	"io"
	"os"
	"time"
)

const optimizationMaxSourceBytes = 32 << 20

func optimizationSource(key string) ([]byte, string, int, int, error) {
	path, err := localObjectPath(key)
	if err != nil {
		return nil, "", 0, 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", 0, 0, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, optimizationMaxSourceBytes+1))
	err = errors.Join(readErr, f.Close())
	if err != nil {
		return nil, "", 0, 0, err
	}
	if len(data) == 0 || len(data) > optimizationMaxSourceBytes {
		return nil, "", 0, 0, errors.New("媒体优化源文件大小超限")
	}
	width, height, err := probeImage(bytes.NewReader(data))
	if err != nil {
		return nil, "", 0, 0, err
	}
	digest := sha256.Sum256(data)
	return data, hex.EncodeToString(digest[:]), width, height, nil
}
func (s *Service) OptimizationEnabled() bool {
	return s.features != nil && len(s.features.FeatureProjects(projectcontract.FeatureMediaOptimize)) > 0
}
func (s *Service) canOptimize(project string) bool {
	return project != "" && s.features != nil && s.features.Features(project, "").Has(projectcontract.FeatureMediaOptimize)
}
func optimizationDisabled() error {
	return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 403)
}

func (s *Service) StartOptimization(ctx context.Context, req *mediadto.OptimizationStartReq) error {
	if req == nil || req.OperatorID == 0 || len(req.IDs) == 0 || len(req.IDs) > 200 {
		return mediaenums.Err(mediaenums.MsgBadRequest)
	}
	if !s.canOptimize(req.ProjectID) {
		return optimizationDisabled()
	}
	valid := false
	for _, kind := range mediamodel.VariantTypes() {
		if kind == req.VariantType {
			valid = true
		}
	}
	if !valid {
		return mediaenums.Err(mediaenums.MsgBadRequest)
	}
	attachments, err := s.am.ListByIDs(ctx, req.IDs)
	if err != nil {
		return err
	}
	ids := map[uint64]bool{}
	for _, id := range req.IDs {
		if id == 0 {
			return mediaenums.Err(mediaenums.MsgBadRequest)
		}
		ids[id] = true
	}
	if len(attachments) != len(ids) {
		return mediaenums.Err(mediaenums.ErrAttachmentNotFound)
	}
	now := time.Now().UTC()
	job := &mediamodel.OptimizationJob{ScopeProjectID: req.ProjectID, ID: uuid.NewString(), State: "queued", Version: 1, VariantType: req.VariantType, OperatorID: req.OperatorID, CreateTime: now, UpdateTime: now}
	items := []mediamodel.OptimizationItem{}
	for _, att := range attachments {
		if att.StorageType != "local" || !variantEligible(att.FileType, att.FileName) {
			return mediaenums.Err(mediaenums.ErrAttachmentNotImage)
		}
		data, digest, w, h, err := optimizationSource(attachmentStorageKey(&att))
		if err != nil {
			return err
		}
		items = append(items, mediamodel.OptimizationItem{ID: uuid.NewString(), JobID: job.ID, AttachmentID: att.ID, SourceGeneration: att.Generation, SourceKey: attachmentStorageKey(&att), SourceDigest: digest, SourceBytes: int64(len(data)), SourceWidth: w, SourceHeight: h, State: "pending", CreateTime: now, UpdateTime: now})
	}
	return s.om.Transaction(ctx, func(tx *gorm.DB) error {
		ordered := make([]uint64, 0, len(items))
		frozen := map[uint64]mediamodel.OptimizationItem{}
		for _, item := range items {
			ordered = append(ordered, item.AttachmentID)
			frozen[item.AttachmentID] = item
		}
		current, err := s.om.LockAttachmentsTx(tx, ordered)
		if err != nil {
			return err
		}
		if len(current) != len(items) {
			return mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		for _, att := range current {
			item := frozen[att.ID]
			if att.Status != mediamodel.AttachmentStatusEnabled || att.Generation != item.SourceGeneration || attachmentStorageKey(&att) != item.SourceKey {
				return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 409)
			}
		}
		if !s.canOptimize(req.ProjectID) {
			return optimizationDisabled()
		}
		return s.om.CreateJobTx(tx, job, items)
	})
}

func (s *Service) ControlOptimization(ctx context.Context, req *mediadto.OptimizationControlReq, action string) error {
	if !s.OptimizationEnabled() {
		return optimizationDisabled()
	}
	if req == nil {
		return mediaenums.Err(mediaenums.MsgBadRequest)
	}
	return s.om.Transaction(ctx, func(tx *gorm.DB) error {
		job, err := s.om.LockJobTx(tx, req.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 404)
		}
		if err != nil {
			return err
		}
		if !s.canOptimize(job.ScopeProjectID) {
			return optimizationDisabled()
		}
		if job.Version != req.Version {
			return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 409)
		}
		state := ""
		switch action {
		case "pause":
			if job.State == "queued" || job.State == "running" {
				state = "paused"
			}
		case "resume":
			if job.State == "paused" {
				state = "queued"
			} else if job.State == "completed" {
				failed, err := s.om.CountFailedTx(tx, job.ID)
				if err != nil {
					return err
				}
				if failed > 0 {
					state = "queued"
				}
			}
		case "cancel":
			if job.State != "cancelled" && job.State != "completed" {
				state = "cancelled"
			}
		}
		if state == "" {
			return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 409)
		}
		return s.om.ControlJobTx(tx, job, state, time.Now().UTC())
	})
}
func (s *Service) OptimizationBoard(ctx context.Context, req *mediadto.OptimizationQuery) (*mediacontract.OptimizationBoard, error) {
	if !s.OptimizationEnabled() {
		return nil, optimizationDisabled()
	}
	projects, err := s.features.ListFeatureProjects(ctx, projectcontract.FeatureMediaOptimize)
	if err != nil {
		return nil, err
	}
	opts := make([]mediacontract.OptimizationProject, 0, len(projects))
	ids := make([]string, 0, len(projects))
	names := make(map[string]string, len(projects))
	for _, p := range projects {
		opts = append(opts, mediacontract.OptimizationProject{ID: p.ID, Name: p.Name})
		ids = append(ids, p.ID)
		names[p.ID] = p.Name
	}
	if len(ids) == 0 {
		return nil, optimizationDisabled()
	}
	jobs, err := s.om.ListJobs(ctx, ids)
	if err != nil {
		return nil, err
	}
	attachments, err := s.om.Candidates(ctx)
	if err != nil {
		return nil, err
	}
	out := &mediacontract.OptimizationBoard{Projects: opts, Jobs: []mediacontract.OptimizationJobInfo{}, Attachments: []mediacontract.OptimizationAttachment{}}
	for _, job := range jobs {
		info := optimizationJobInfo(job)
		info.ProjectName = names[job.ScopeProjectID]
		out.Jobs = append(out.Jobs, info)
	}
	for _, att := range attachments {
		if variantEligible(att.FileType, att.FileName) {
			out.Attachments = append(out.Attachments, mediacontract.OptimizationAttachment{ID: att.ID, Name: att.FileName, Bytes: att.FileSize})
		}
	}
	if req != nil && req.JobID != "" {
		out.Report, err = s.OptimizationStatus(ctx, req)
	}
	return out, err
}
func optimizationJobInfo(job mediamodel.OptimizationJob) mediacontract.OptimizationJobInfo {
	return mediacontract.OptimizationJobInfo{ID: job.ID, State: job.State, Version: job.Version, VariantType: job.VariantType, CreateTime: job.CreateTime}
}
func (s *Service) OptimizationStatus(ctx context.Context, req *mediadto.OptimizationQuery) (*mediacontract.OptimizationReport, error) {
	if req == nil || req.JobID == "" {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}
	if !s.OptimizationEnabled() {
		return nil, optimizationDisabled()
	}
	job, err := s.om.Job(ctx, req.JobID)
	if err != nil {
		return nil, err
	}
	if !s.canOptimize(job.ScopeProjectID) {
		return nil, optimizationDisabled()
	}
	items, err := s.om.Items(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	out := &mediacontract.OptimizationReport{Job: optimizationJobInfo(*job), Total: len(items), Items: []mediacontract.OptimizationItemInfo{}}
	out.Active = job.State == "queued" || job.State == "running"
	out.CanPause = out.Active
	out.CanCancel = out.Active || job.State == "paused"
	out.CanResume = job.State == "paused"
	for _, item := range items {
		fact := mediacontract.OptimizationItemInfo{ID: item.ID, AttachmentID: item.AttachmentID, Name: item.SourceKey, State: item.State, FailureKind: item.FailureKind, SourceWidth: item.SourceWidth, SourceHeight: item.SourceHeight, OutputWidth: item.OutputWidth, OutputHeight: item.OutputHeight, SourceBytes: item.SourceBytes, OutputBytes: item.OutputBytes, OutputKey: item.OutputKey, Reused: item.Reused}
		switch item.State {
		case "ready":
			out.Ready++
			fact.SavedBytes = item.SourceBytes - item.OutputBytes
			out.SourceBytes += item.SourceBytes
			out.OutputBytes += item.OutputBytes
		case "failed":
			out.Failed++
		case "stale":
			out.Stale++
		case "pending", "processing":
			out.Pending++
		}
		out.Items = append(out.Items, fact)
	}
	out.SavedBytes = out.SourceBytes - out.OutputBytes
	if job.State == "completed" && out.Failed > 0 {
		out.CanResume = true
	}
	return out, nil
}

// ClaimOptimizationItems 领取的是带控制版本与token的业务项，重启只接续过期租约。
func (s *Service) ClaimOptimizationItems(ctx context.Context, limit int) ([]mediacontract.OptimizationClaim, error) {
	if limit <= 0 || limit > 4 {
		limit = 4
	}
	if s.features == nil {
		return nil, nil
	}
	projects := s.features.FeatureProjects(projectcontract.FeatureMediaOptimize)
	if len(projects) == 0 {
		return nil, nil
	}
	claims := []mediacontract.OptimizationClaim{}
	now := time.Now().UTC()
	err := s.om.Transaction(ctx, func(tx *gorm.DB) error {
		rows, err := s.om.ClaimCandidatesTx(tx, projects, now, limit)
		if err != nil {
			return err
		}
		for _, candidate := range rows {
			job, err := s.om.LockJobTx(tx, candidate.JobID)
			if err != nil {
				return err
			}
			if !s.canOptimize(job.ScopeProjectID) {
				continue
			}
			row, err := s.om.LockItemTx(tx, candidate.ID)
			if err != nil {
				return err
			}
			if (job.State != "queued" && job.State != "running") || (row.State != "pending" && (row.State != "processing" || row.LeaseUntil == nil || row.LeaseUntil.After(now))) {
				continue
			}
			token := uuid.NewString()
			if err := s.om.ClaimItemTx(tx, row, job, token, now); err != nil {
				return err
			}
			claims = append(claims, mediacontract.OptimizationClaim{ScopeProjectID: job.ScopeProjectID, ID: row.ID, JobID: job.ID, Token: token, VariantType: job.VariantType, Version: job.Version, AttachmentID: row.AttachmentID, SourceGeneration: row.SourceGeneration, SourceKey: row.SourceKey, SourceDigest: row.SourceDigest, SourceBytes: row.SourceBytes, SourceWidth: row.SourceWidth, SourceHeight: row.SourceHeight})
		}
		return nil
	})
	return claims, err
}

// CompleteOptimizationClaim 在同一事务核对控制版本、领取身份与附件generation后才发布变体及计入统计。
func (s *Service) CompleteOptimizationClaim(ctx context.Context, claim mediacontract.OptimizationClaim, result mediacontract.OptimizationResult, state, kind string) error {
	if !s.canOptimize(claim.ScopeProjectID) {
		return optimizationDisabled()
	}
	return s.om.Transaction(ctx, func(tx *gorm.DB) error {
		job, err := s.om.LockJobTx(tx, claim.JobID)
		if err != nil {
			return err
		}
		if job.ScopeProjectID != claim.ScopeProjectID || !s.canOptimize(job.ScopeProjectID) {
			return optimizationDisabled()
		}
		if err := s.vm.LockAttachmentTx(ctx, tx, claim.AttachmentID); err != nil {
			return err
		}
		att, attErr := s.om.LockAttachmentTx(tx, claim.AttachmentID)
		if attErr != nil && !errors.Is(attErr, gorm.ErrRecordNotFound) {
			return attErr
		}
		row, err := s.om.LockItemTx(tx, claim.ID)
		if err != nil {
			return err
		}
		if row.JobID != claim.JobID || row.AttachmentID != claim.AttachmentID || row.SourceGeneration != claim.SourceGeneration || row.SourceDigest != claim.SourceDigest || row.SourceKey != claim.SourceKey || job.VariantType != claim.VariantType || row.LeaseUntil == nil || !row.LeaseUntil.After(time.Now().UTC()) || job.Version != claim.Version || (job.State != "queued" && job.State != "running") || row.State != "processing" || row.ClaimToken == nil || *row.ClaimToken != claim.Token || row.ClaimVersion == nil || *row.ClaimVersion != claim.Version {
			return nil
		}
		if attErr != nil || att.Status != mediamodel.AttachmentStatusEnabled || att.Generation != claim.SourceGeneration || attachmentStorageKey(att) != claim.SourceKey {
			state, kind = "stale", "source_changed"
		}
		if state == "ready" {
			_, digest, _, _, err := optimizationSource(claim.SourceKey)
			if err != nil {
				state, kind = "failed", "source_unavailable"
			} else if digest != claim.SourceDigest {
				state, kind = "stale", "source_changed"
			}
		}
		ready := mediamodel.VariantReady{}
		if state == "ready" {
			path, err := localObjectPath(result.Key)
			if err != nil {
				return err
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if info.Size() != result.Bytes || result.Bytes <= 0 || result.Bytes > 2*optimizationMaxSourceBytes {
				return errors.New("优化产物字节与实际文件不一致")
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			expected := variantObjectKeyFingerprinted(claim.SourceKey, claim.VariantType, claim.SourceGeneration, contentFingerprint(body))
			cfg, format, err := image.DecodeConfig(bytes.NewReader(body))
			if err != nil {
				return err
			}
			mime := "image/jpeg"
			kind := "jpeg"
			if claim.VariantType == mediamodel.VariantTypeWebp {
				mime = "image/webp"
				kind = "webp"
			}
			if result.Key != expected || format != kind || result.Mime != mime || cfg.Width != result.Width || cfg.Height != result.Height {
				return errors.New("优化产物身份或尺寸与编码结果不一致")
			}
		}
		if !s.canOptimize(job.ScopeProjectID) {
			return optimizationDisabled()
		}
		if state == "ready" {
			ready = mediamodel.VariantReady{FilePath: result.Key, FileSize: result.Bytes, Width: result.Width, Height: result.Height, MimeType: result.Mime, UpdatedAt: time.Now().UTC()}
			if err := s.om.PublishVariantTx(tx, row, claim.VariantType, ready); err != nil {
				return err
			}
		}
		if err := s.om.FinishItemTx(tx, row, state, kind, ready, result.Reused, time.Now().UTC()); err != nil {
			return err
		}
		return s.om.CompleteJobIfIdleTx(tx, job.ID, time.Now().UTC())
	})
}
func (s *Service) ProcessOptimizationClaim(ctx context.Context, claim mediacontract.OptimizationClaim) error {
	if !s.canOptimize(claim.ScopeProjectID) {
		return optimizationDisabled()
	}
	unlock := s.lockAttachment(claim.AttachmentID)
	defer unlock()
	data, digest, _, _, err := optimizationSource(claim.SourceKey)
	if err != nil {
		return s.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{}, "failed", "source_unavailable")
	}
	if digest != claim.SourceDigest {
		return s.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{}, "stale", "source_changed")
	}
	source, err := decodeImage(bytes.NewReader(data))
	if err != nil {
		return s.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{}, "failed", "source_invalid")
	}
	variants, err := s.vm.ListByAttachment(ctx, claim.AttachmentID)
	if err != nil {
		return err
	}
	oldDigest := ""
	oldKey := ""
	for _, variant := range variants {
		if variant.VariantType == claim.VariantType && variant.Status == mediamodel.VariantStatusReady {
			if path, err := localObjectPath(variant.FilePath); err == nil {
				if body, err := os.ReadFile(path); err == nil {
					sum := sha256.Sum256(body)
					oldDigest = hex.EncodeToString(sum[:])
					oldKey = variant.FilePath
				}
			}
		}
	}
	produced, err := produceVariant(source, claim.VariantType, claim.SourceKey, claim.SourceGeneration)
	if err != nil {
		return s.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{}, "failed", "encode_failed")
	}
	bodyPath, err := localObjectPath(produced.Key)
	if err != nil {
		return err
	}
	body, err := os.ReadFile(bodyPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	reused := oldKey == produced.Key && oldDigest == hex.EncodeToString(sum[:])
	return s.CompleteOptimizationClaim(ctx, claim, mediacontract.OptimizationResult{Key: produced.Key, Mime: produced.Mime, Bytes: produced.Size, Width: produced.Width, Height: produced.Height, Reused: reused}, "ready", "")
}
func (s *Service) ProcessOptimizationBatch(ctx context.Context, limit int) (int, error) {
	claims, err := s.ClaimOptimizationItems(ctx, limit)
	if err != nil {
		return 0, err
	}
	count := 0
	var failures []error
	for _, claim := range claims {
		if err := ctx.Err(); err != nil {
			return count, errors.Join(append(failures, err)...)
		}
		if err := s.ProcessOptimizationClaim(ctx, claim); err != nil {
			failures = append(failures, fmt.Errorf("optimization item %s: %w", claim.ID, err))
		} else {
			count++
		}
	}
	return count, errors.Join(failures...)
}
func (s *Service) StartOptimizationScheduler(ctx context.Context) func() {
	return lifecycle.PeriodicTask{Interval: 2 * time.Second, Timeout: time.Minute, OnPanic: func(value any) {
		logger.Scene("media.optimization").With("panic", value).Error(nil, "媒体优化本轮异常，保留持久任务恢复")
	}, Round: func(ctx context.Context) {
		if _, err := s.ProcessOptimizationBatch(ctx, 2); err != nil {
			logger.Scene("media.optimization").Error(err, "媒体优化批次执行失败，未完成项保留")
		}
	}}.Start(ctx)
}
