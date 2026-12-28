// Package aiworkspace 为个人与工程宿主装配同一个工作台上下文。
package aiworkspace

import (
	"context"
	"errors"

	aicontract "go_wp/internal/module/ai/contract"
	knowledgecontract "go_wp/internal/module/knowledge/contract"
	skillcontract "go_wp/internal/module/skill/contract"
	skillservice "go_wp/internal/module/skill/service"
	"go_wp/pkg/enums"
)

// Directory 由带工程与站点能力的宿主提供。范围授权由工作台服务和下游服务各自核对。
type Directory interface {
	ListProjects(context.Context) ([]aicontract.WorkbenchProject, error)
	ListSites(context.Context, string) ([]aicontract.WorkbenchSite, error)
	GetSite(context.Context, string, string) (*aicontract.WorkbenchSite, error)
}

type Context struct {
	knowledge knowledgecontract.SearchService
	skills    *skillservice.Service
	directory Directory
}

var _ aicontract.WorkbenchContextPort = (*Context)(nil)
var _ aicontract.ActiveSiteDirectory = (*Context)(nil)

// New 未接入目录时仅允许在个人空间检索或运行技能。
func New(knowledge knowledgecontract.SearchService, skills *skillservice.Service, directory Directory) *Context {
	return &Context{knowledge: knowledge, skills: skills, directory: directory}
}

func (a *Context) ActiveSiteNames(ids []string) []aicontract.WorkbenchSite {
	if a != nil {
		if directory, ok := a.directory.(aicontract.ActiveSiteDirectory); ok {
			return directory.ActiveSiteNames(ids)
		}
	}
	return nil
}

func (a *Context) ListProjects(ctx context.Context) ([]aicontract.WorkbenchProject, error) {
	if a == nil || a.directory == nil {
		return []aicontract.WorkbenchProject{}, nil
	}
	return a.directory.ListProjects(ctx)
}

func (a *Context) ListSites(ctx context.Context, projectID string) ([]aicontract.WorkbenchSite, error) {
	if a == nil || a.directory == nil {
		return []aicontract.WorkbenchSite{}, nil
	}
	return a.directory.ListSites(ctx, projectID)
}

func (a *Context) GetSite(ctx context.Context, projectID, siteID string) (*aicontract.WorkbenchSite, error) {
	if a == nil || a.directory == nil {
		return nil, nil
	}
	return a.directory.GetSite(ctx, projectID, siteID)
}

func (a *Context) SearchKnowledge(ctx context.Context, projectID, siteID, query string, limit int) ([]aicontract.WorkbenchKnowledge, error) {
	if projectID != "" && (a == nil || a.directory == nil) || siteID != "" && projectID == "" {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	if a == nil || a.knowledge == nil {
		return nil, nil
	}
	hits, err := a.knowledge.Search(ctx, knowledgecontract.SearchReq{ProjectID: projectID, SiteID: siteID, Query: query, Limit: limit, NaturalLanguage: true})
	if err != nil {
		return nil, err
	}
	out := make([]aicontract.WorkbenchKnowledge, 0, len(hits))
	for _, h := range hits {
		out = append(out, aicontract.WorkbenchKnowledge{Scope: h.Scope, SiteID: h.SiteID, SourceType: h.SourceType, DocKey: h.DocKey, Title: h.Title, VersionNo: h.VersionNo, ChunkNo: h.ChunkNo, Snippet: h.Snippet})
	}
	return out, nil
}

func (a *Context) ListSkills(ctx context.Context, projectID string) ([]aicontract.WorkbenchSkill, error) {
	if projectID != "" && (a == nil || a.directory == nil) {
		return nil, enums.AuthError(enums.ErrPermissionDenied)
	}
	if a == nil || a.skills == nil {
		return nil, nil
	}
	page, err := a.skills.Page(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errors.New("工作台技能目录缺少响应")
	}
	out := make([]aicontract.WorkbenchSkill, 0, len(page.Skills))
	for _, s := range page.Skills {
		if !s.Enabled {
			continue
		}
		out = append(out, aicontract.WorkbenchSkill{
			Key:         s.Key,
			Name:        s.Name,
			Description: s.Description,
		})
	}
	return out, nil
}

func (a *Context) RunSkill(ctx context.Context, projectID, skillKey, params string, actorID uint64) (string, error) {
	if projectID != "" && (a == nil || a.directory == nil) {
		return "", enums.AuthError(enums.ErrPermissionDenied)
	}
	if a == nil || a.skills == nil {
		return "", errors.New("工作台技能未接入")
	}
	res, err := a.skills.RunForJob(ctx, skillcontract.RunRequest{
		ProjectID: projectID,
		SkillKey:  skillKey,
		Params:    params,
		ActorID:   actorID,
	})
	if err != nil {
		return "", err
	}
	if res == nil {
		return "", errors.New("工作台技能缺少响应")
	}
	return string(res.Result), nil
}

func (a *Context) RecallDesign(ctx context.Context, projectID, topic, query string) (string, error) {
	if projectID != "" && (a == nil || a.directory == nil) {
		return "", enums.AuthError(enums.ErrPermissionDenied)
	}
	if a == nil || a.skills == nil || a.knowledge == nil {
		return "", nil
	}
	return a.skills.RecallDesign(ctx, projectID, topic, query)
}
