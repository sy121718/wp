package knowledgeservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgeenums "go_wp/internal/module/knowledge/enums"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/web/actor"
)

// ProjectDirectory 只提供选择工程所需的标识与名称；未安装工程模块时可省略。
type ProjectDirectory interface {
	ListProjectOptions(context.Context) ([]knowledgedto.ProjectOption, error)
}

// projectOptions 只有获准读取工程目录后才查询。传入工程必须确实属于该目录，
// 避免用户绕过选择器直接提交工程 ID。独立内部服务未接入后台权限时保持原有工程契约。
func (s *Service) projectOptions(ctx context.Context, requested string) ([]knowledgedto.ProjectOption, error) {
	projectID := strings.TrimSpace(requested)
	if projectID != "" {
		if err := validateUUIDParam(projectID); err != nil {
			return nil, err
		}
	}
	if s.canListProjects == nil {
		return nil, nil
	}
	uid, err := accountIdentity(ctx)
	if err != nil {
		return nil, err
	}
	allowed, err := s.canListProjects(uid)
	if err != nil {
		return nil, err
	}
	if !allowed || s.projects == nil {
		if projectID != "" {
			return nil, enums.AuthError(enums.ErrPermissionDenied)
		}
		return nil, nil
	}
	projects, err := s.projects.ListProjectOptions(ctx)
	if err != nil || projectID == "" {
		return projects, err
	}
	for _, project := range projects {
		if strings.EqualFold(project.ID, projectID) {
			return projects, nil
		}
	}
	return nil, enums.AuthError(enums.ErrPermissionDenied)
}

func (s *Service) authorizeProject(ctx context.Context, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return nil
	}
	_, err := s.projectOptions(ctx, projectID)
	return err
}

func accountIdentity(ctx context.Context) (int64, error) {
	uid := actor.From(ctx).ID
	if uid <= 0 {
		return 0, enums.AuthError(enums.ErrUnauthorized)
	}
	return uid, nil
}

func knowledgeScope(projectID, siteID string, owner int64) string {
	switch {
	case siteID != "":
		return "site"
	case projectID != "":
		return "project"
	case owner > 0:
		return "personal"
	default:
		return "platform"
	}
}

// accountTx 在受信账号的事务内选择所属空间；发布权只能由独立平台入口申请。
func accountTx[R any](ctx context.Context, s *Service, platform bool, fn func(*gorm.DB, int64) (R, error)) (R, error) {
	var zero R
	uid, err := accountIdentity(ctx)
	if err != nil {
		return zero, err
	}
	owner := uid
	if platform {
		if s.canPublish == nil {
			return zero, enums.AuthError(enums.ErrPermissionDenied)
		}
		allowed, err := s.canPublish(uid)
		if err != nil {
			return zero, err
		}
		if !allowed {
			return zero, enums.AuthError(enums.ErrPermissionDenied)
		}
		owner = 0
	}
	return database.WithTx(ctx, s.m.DB(), func(tx *gorm.DB) (R, error) {
		if err := knowledgemodel.ScopeAccountTx(tx, uid, platform); err != nil {
			return zero, err
		}
		result, err := fn(tx, owner)
		// 如果调用方复用外层事务，完成后不保留账户身份或平台发布权。
		if err == nil {
			err = knowledgemodel.ScopeAccountTx(tx, 0, false)
		}
		return result, err
	})
}

func (s *Service) saveAccount(ctx context.Context, platform bool, doc *knowledgemodel.Document, v *knowledgemodel.Version, chunks []knowledgemodel.Chunk) error {
	_, err := accountTx(ctx, s, platform, func(tx *gorm.DB, owner int64) (struct{}, error) {
		var done struct{}
		current, err := knowledgemodel.LockAccountTx(tx, owner, doc.DocKey)
		if err != nil {
			return done, err
		}
		next := &knowledgemodel.AccountVersion{
			ID: v.ID, OwnerID: owner, DocumentID: doc.ID, DocKey: doc.DocKey, Title: doc.Title, DocType: doc.DocType, SourceURI: doc.SourceURI,
			VersionNo: 1, IsCurrent: true, Content: v.Content, ContentSHA256: v.ContentSHA256, ObservedAt: v.ObservedAt,
		}
		if current != nil {
			if current.DeletedAt == nil && current.ContentSHA256 == v.ContentSHA256 {
				return done, nil
			}
			next.DocumentID = current.DocumentID
			next.VersionNo = current.VersionNo + 1
			if err := knowledgemodel.RetireAccountVersionTx(tx, owner, current.ID); err != nil {
				return done, err
			}
		}
		if err := knowledgemodel.CreateAccountVersionTx(tx, next); err != nil {
			return done, err
		}
		return done, knowledgemodel.CreateAccountChunksTx(tx, next, chunks)
	})
	return err
}

// ImportPlatform 只接受不带工程的显式发布请求。
func (s *Service) ImportPlatform(ctx context.Context, req *knowledgedto.KnowledgeImportReq) error {
	if req == nil || strings.TrimSpace(req.Project) != "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	return s.importDocument(ctx, req, true)
}

func (s *Service) DeletePlatform(ctx context.Context, projectID, documentID string) error {
	if strings.TrimSpace(projectID) != "" {
		return knowledgeenums.Err(knowledgeenums.ErrKnowledgeInvalid)
	}
	return s.deleteDocument(ctx, projectID, documentID, true)
}
