package skillservice

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	skilldto "go_wp/internal/module/skill/dto"
	skillenums "go_wp/internal/module/skill/enums"
	skillmodel "go_wp/internal/module/skill/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/skillrepo"
)

func (s *Service) repositoryAccess(ctx context.Context, project string, uid uint64) error {
	if uid == 0 || s.projects == nil {
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	projects, err := s.projectOptions(ctx)
	if err != nil {
		return err
	}
	return validateProject(project, projects)
}

// PreviewRepository 先验工程授权，下载、解析完成后再短事务保存本人本工程内唯一预览。
func (s *Service) PreviewRepository(ctx context.Context, req *skilldto.RepositoryPreviewReq, uid uint64) (*skilldto.RepositoryPreview, error) {
	bad := skillenums.Err(skillenums.ErrRepoInvalid)
	large := skillenums.Err(skillenums.ErrRepoLarge)
	if req == nil || len(req.Archive) > 1 {
		return nil, bad
	}
	if err := s.repositoryAccess(ctx, req.Project, uid); err != nil {
		return nil, err
	}
	src, err := skillrepo.ParseSource(req.Repository)
	if err != nil {
		return nil, bad
	}
	offline := len(req.Archive) > 0
	// 浏览器空文件控件可编码为零长度的占位；有文件名的空 ZIP 仍然拒绝。
	if offline && req.Archive[0] != nil && req.Archive[0].Filename == "" && req.Archive[0].Size == 0 {
		offline = false
	}
	var raw []byte
	if offline {
		header := req.Archive[0]
		if header == nil || header.Size <= 0 || !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
			return nil, bad
		}
		if header.Size > skillrepo.MaxArchive {
			return nil, large
		}
		f, err := header.Open()
		if err != nil {
			return nil, bad
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, skillrepo.MaxArchive+1))
		if err != nil {
			return nil, bad
		}
	} else {
		raw, err = skillrepo.Download(ctx, src)
		if errors.Is(err, skillrepo.ErrLimit) {
			return nil, large
		}
		if err != nil {
			return nil, skillenums.Err(skillenums.ErrRepoFetch)
		}
	}
	pack, err := skillrepo.Parse(src, raw)
	if errors.Is(err, skillrepo.ErrLimit) {
		return nil, large
	}
	if err != nil {
		return nil, bad
	}
	records, err := json.Marshal(pack.Records)
	if err != nil {
		return nil, err
	}
	if len(records) > 12<<20 {
		return nil, large
	}
	key := "repo_" + digest([]byte(src.Repository + "\n" + pack.Entry))[:24]
	now := time.Now().UTC()
	row := &skillmodel.RepositoryVersion{ID: uuid.NewString(), ProjectID: req.Project, SkillKey: key, Repository: src.Repository, Entry: pack.Entry, Revision: pack.Commit, Offline: offline, ContentHash: pack.Hash, Name: pack.Name, Description: pack.Description, Records: records, ActorID: uid, ExpiresAt: now.Add(20 * time.Minute)}
	err = rls.InProjectScope(ctx, s.m.DB(), req.Project, func(tx *gorm.DB) error {
		current, err := s.m.LockRepositoryTx(tx, req.Project, key)
		if err != nil {
			return err
		}
		row.Generation = current.Generation
		if err = s.m.DeletePreviewsTx(tx, req.Project, uid, now); err != nil {
			return err
		}
		return s.m.CreatePreviewTx(tx, row)
	})
	if database.IsUniqueViolation(err) {
		return nil, skillenums.Err(skillenums.ErrRepoConflict)
	}
	if err != nil {
		return nil, err
	}
	samples := repositoryMatches(pack.Records, "界面设计 排版 色彩 风格 按钮悬停 动效", 4)
	if len(samples) == 0 {
		for _, record := range pack.Records[:min(3, len(pack.Records))] {
			samples = append(samples, repositoryFinding(record))
		}
	}
	return &skilldto.RepositoryPreview{Project: req.Project, Skill: key, Version: row.ID, Repository: src.Repository, Entry: pack.Entry, Revision: pack.Commit, Hash: pack.Hash, Name: pack.Name, Description: pack.Description, Offline: offline, Files: pack.Files, Records: len(pack.Records), Omitted: pack.Omitted, Unsupported: pack.Unsupported, Samples: samples}, nil
}

// ActivateRepository 只接受本人的未过期预览，或来自同一工程同一技能的已安装版本。
func (s *Service) ActivateRepository(ctx context.Context, req *skilldto.RepositoryActivateReq, uid uint64, restore bool) error {
	conflict := skillenums.Err(skillenums.ErrRepoConflict)
	if req == nil || !strings.HasPrefix(req.Skill, "repo_") || uuid.Validate(req.Version) != nil {
		return conflict
	}
	if err := s.repositoryAccess(ctx, req.Project, uid); err != nil {
		return err
	}
	err := rls.InProjectScope(ctx, s.m.DB(), req.Project, func(tx *gorm.DB) error {
		current, err := s.m.LockRepositoryTx(tx, req.Project, req.Skill)
		if err != nil {
			return err
		}
		target, err := s.m.LockVersionTx(tx, req.Project, req.Skill, req.Version)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return conflict
		}
		if err != nil {
			return err
		}
		if target.SkillKey != req.Skill || target.Active {
			return conflict
		}
		now := time.Now().UTC()
		if restore {
			if target.InstalledAt == nil || current.ID == "" || req.Generation != current.Generation {
				return conflict
			}
		} else {
			if target.InstalledAt != nil || target.ActorID != uid || !target.ExpiresAt.After(now) || target.Generation != current.Generation || current.ContentHash == target.ContentHash {
				return conflict
			}
			target.InstalledAt = &now
		}
		if current.ID != "" {
			if err = s.m.RetireVersionTx(tx, req.Project, current.ID); err != nil {
				return err
			}
		}
		target.Enabled = current.ID == "" || current.Enabled
		target.Generation = uuid.NewString()
		return s.m.ActivateVersionTx(tx, target)
	})
	if database.IsUniqueViolation(err) {
		return conflict
	}
	return err
}

func (s *Service) repositoryRows(ctx context.Context, project string) ([]skilldto.SkillRow, error) {
	rows, err := s.m.RepositoryCatalog(ctx, project)
	if err != nil {
		return nil, err
	}
	history := make(map[string][]skilldto.RepositoryHistory)
	for _, row := range rows {
		if !row.Active {
			history[row.SkillKey] = append(history[row.SkillKey], skilldto.RepositoryHistory{Version: row.ID, Revision: row.Revision, Offline: row.Offline, Hash: row.ContentHash})
		}
	}
	var result []skilldto.SkillRow
	for _, row := range rows {
		if row.Active {
			result = append(result, skilldto.SkillRow{Key: row.SkillKey, Name: row.Name, Description: row.Description, Version: row.ContentHash[:12], Enabled: row.Enabled, NextEnabled: !row.Enabled, Repository: row.Repository, Entry: row.Entry, Revision: row.Revision, Hash: row.ContentHash, Offline: row.Offline, Generation: row.Generation, History: history[row.SkillKey]})
		}
	}
	return result, nil
}
