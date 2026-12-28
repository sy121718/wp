package aiservice

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/enums"
)

var (
	targetProject = regexp.MustCompile(`(?i)(?:工程|项目|\bproject)\s*[:：=「“"]|(?:当前|这个|该)(?:工程|项目)|[\p{Han}a-z0-9]+(?:工程|项目)(?:的|下|里)`)
	targetSite    = regexp.MustCompile(`(?i)(?:站点|店铺|网站|\bsite)\s*[:：=「“"]|(?:当前|这个|该)(?:站点|店铺)|[\p{Han}a-z0-9]+(?:站点|店铺|分店|旗舰店)(?:的|下|里)|(?:美国|英国|欧洲|日本|德国|法国|北美|国际|海外|国内|中国|澳洲|加拿大|东南亚)站的`)
	targetRead    = regexp.MustCompile(`(?i)查询|分析|统计|查看|看看|检查|汇总|诊断|对比|评估|多少|列出|趋势|盘点|总结|\b(?:show|list|check|review|analy[sz]e|summari[sz]e|compare|how many)\b`)
	targetChange  = regexp.MustCompile(`(?i)创建|生成|删除|保存|修改|更新|发布|调整|执行|发送|购买|下单|定时|每天|每周|计划|启用|停用|自动|记住|设置|\b(?:create|save|delete|publish|update|edit|send|schedule|daily|weekly|enable|disable|run|remember|set)\b`)
)

func mentionsTarget(input, name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	if utf8.RuneCountInString(name) == 1 {
		for _, mark := range []string{"工程", "项目", "站点", "店铺", "站"} {
			if strings.Contains(input, name+mark) || strings.Contains(input, mark+name) || strings.Contains(input, mark+"："+name) || strings.Contains(input, mark+":"+name) {
				return true
			}
		}
		return false
	}
	word := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_' }
	for rest := input; ; {
		i := strings.Index(rest, name)
		if i < 0 {
			return false
		}
		end := i + len(name)
		if (i == 0 || !word(name[0]) || !word(rest[i-1])) && (end == len(rest) || !word(name[len(name)-1]) || !word(rest[end])) {
			return true
		}
		rest = rest[end:]
	}
}

// WorkbenchTarget 只匹配用户问题的第一行。页面标题、地址、附件、知识检索结果和模型生成文本均不参与目标选择。
// 结果只是界面候选。发送后走原有作用域、任务和写权限校验，不接受客户端传入的名称作为权限依据。
func (s *Service) WorkbenchTarget(ctx context.Context, uid int64, req *aidto.WorkbenchTargetReq) (*aidto.WorkbenchTargetResp, error) {
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, true)
	if err != nil {
		return nil, err
	}
	return s.resolveTarget(ctx, scope, req.Input, req.Workflow)
}

func (s *Service) resolveTarget(ctx context.Context, scope workbenchScope, input, workflow string) (*aidto.WorkbenchTargetResp, error) {
	out := &aidto.WorkbenchTargetResp{ProjectID: scope.project, ProjectName: scope.name, SiteID: scope.site, SiteName: scope.siteName()}
	first, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(input)), "\n")
	first, _, _ = strings.Cut(first, "https://")
	first, _, _ = strings.Cut(first, "http://")
	if len(first) > 4096 {
		first = ""
	}
	ask := aienums.Err(aienums.ErrTargetChoose)
	conflict := aienums.Err(aienums.ErrTargetLocked)
	var named string
	for _, p := range scope.projects {
		if p.ID == "" || !mentionsTarget(first, p.Name) {
			continue
		}
		if named != "" && named != p.ID {
			return nil, ask
		}
		named = p.ID
		if scope.project != "" && scope.project != p.ID {
			return nil, conflict
		}
		out.ProjectID, out.ProjectName = p.ID, p.Name
	}
	// 每个查询只进入一个工程的 RLS 事务。只有一个可见工程也不能直接把它当成本轮目标。
	candidate := out.ProjectID
	if candidate == "" && len(scope.projects) == 1 {
		candidate = scope.projects[0].ID
	}
	foreignMatch := false
	if len(scope.projects) > 1 && scope.ListSites && first != "" {
		if index, ok := s.pages.Context.(aicontract.ActiveSiteDirectory); ok {
			ids := make([]string, 0, len(scope.projects))
			visible := make(map[string]string, len(scope.projects))
			for _, p := range scope.projects {
				if p.ID != "" {
					ids = append(ids, p.ID)
					visible[p.ID] = p.Name
				}
			}
			for _, r := range index.ActiveSiteNames(ids) {
				project, ok := visible[r.ProjectID]
				if !ok || r.ID == "" || !mentionsTarget(first, r.Name) {
					continue
				}
				// 默认站点可能直接继承了工程名称。先认工程，不把同一处名称再次当作站点。
				if strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(project)) {
					continue
				}
				if candidate != "" {
					if candidate != r.ProjectID {
						foreignMatch = true
					}
					continue
				}
				if out.SiteID != "" && (out.SiteID != r.ID || out.ProjectID != r.ProjectID) {
					return nil, ask
				}
				out.ProjectID, out.ProjectName, out.SiteID, out.SiteName = r.ProjectID, project, r.ID, r.Name
			}
			if candidate == "" && out.SiteID != "" {
				latest, err := s.pages.Context.GetSite(ctx, out.ProjectID, out.SiteID)
				if err != nil {
					return nil, err
				}
				if latest == nil || latest.ProjectID != out.ProjectID || latest.ID != out.SiteID || latest.Name != out.SiteName {
					return nil, ask
				}
			}
		}
	}
	if candidate != "" && scope.project == "" && scope.ListSites && first != "" {
		rows, err := s.pages.Context.ListSites(ctx, candidate)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ProjectID != candidate || r.ID == "" {
				return nil, enums.AuthError(enums.ErrPermissionDenied)
			}
			scope.sites = append(scope.sites, aidto.WorkbenchSiteItem{ID: r.ID, Name: r.Name})
		}
	}
	var site string
	for _, r := range scope.sites {
		if strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(out.ProjectName)) || !mentionsTarget(first, r.Name) {
			continue
		}
		if site != "" && r.ID != site {
			return nil, ask
		}
		site = r.ID
		if scope.site != "" && scope.site != r.ID {
			return nil, conflict
		}
		if out.ProjectID == "" {
			out.ProjectID, out.ProjectName = candidate, scope.projects[0].Name
		}
		out.SiteID, out.SiteName = r.ID, r.Name
	}
	if foreignMatch && site == "" {
		return nil, conflict
	}
	if out.ProjectID == "" && targetProject.MatchString(first) || out.SiteID == "" && targetSite.MatchString(first) {
		return nil, ask
	}
	if out.ProjectID != scope.project || out.SiteID != scope.site {
		out.ReadOnly = (workflow == "operations" || workflow == "seo" || targetRead.MatchString(first)) && !targetChange.MatchString(first)
	}
	return out, nil
}

// 已绑定任务、表单和排期的目标不可通过用户文本改写。需要换范围时先回到选择器。
func (s *Service) requireTarget(ctx context.Context, scope workbenchScope, input string) error {
	target, err := s.resolveTarget(ctx, scope, input, "")
	if err != nil {
		return err
	}
	if target.ProjectID != scope.project || target.SiteID != scope.site {
		return aienums.Err(aienums.ErrTargetLocked)
	}
	return nil
}
