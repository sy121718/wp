package pageservice

import (
	"context"
	"strings"

	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/l10n"
	"go_wp/pkg/publish"
)

// redirectPlanFor 在构建期冻结本批激活要写出的 301：
// 该语种已发布路径与冻结的规范新路径不同，就是一条旧路径 → 新路径的移动。
// 保存 slug 只改编辑态，这里算的是「本批真正会切换的那一组路径事实」。
func (s *Service) redirectPlanFor(ctx context.Context, page *pagemodel.PageEntity, plan publish.PublicationPlan) (*publish.RedirectPlan, error) {
	if s == nil || page == nil || plan.Routes == nil || plan.Routes.Len() == 0 {
		return nil, nil
	}
	moves := make([]publish.RedirectMove, 0, len(plan.SiteLangs))
	for _, lang := range plan.SiteLangs {
		to, ok := plan.Routes.Path(l10n.EntityPage, page.ID, lang)
		if !ok || strings.TrimSpace(to) == "" {
			continue
		}
		from, err := s.publishedPathOf(ctx, page, lang)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(from) == "" || from == to {
			continue
		}
		moves = append(moves, publish.RedirectMove{From: from, To: to})
	}
	return publish.NewRedirectPlan(moves), nil
}

// plannedRedirect 判断本次旧路径处置是否应写出 301：
// 只有出现在冻结重定向计划里的移动才写产物，其余仍按解除激活处置。
func plannedRedirect(plan publish.PublicationPlan, oldPath, newPath string) bool {
	if plan.Redirects == nil {
		return false
	}
	move, ok := plan.Redirects.MoveOf(oldPath)
	return ok && move.To == newPath
}
