package pageservice

import (
	"context"
	"errors"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/logger"
)

// isPageValidationFailure 判断编译错误是否来自页面校验，而不是纯渲染错误。
//
// 严格发布模式下 incomplete 同样阻断发布，因此这里也把它算作校验失败；
// 缺少内容解析器等渲染错误不算，避免把节点诊断写进无关失败。
func isPageValidationFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, core.ErrIncompleteNode) {
		return true
	}
	var nodeErr *builder.NodeInvalidError
	var setErr *builder.PageSettingsError
	var depthErr *builder.NodeDepthError
	return errors.As(err, &nodeErr) || errors.As(err, &setErr) || errors.As(err, &depthErr)
}

// logPageDiagnostics 把整页诊断清单写成结构化构建日志。
//
// 诊断只进日志，不改变对外错误文本：每个问题一行，共享 total 便于关联；
// 没有可定位问题时不写任何日志。mode 取 preview / publish，与编译模式一致。
func logPageDiagnostics(ctx context.Context, page *builder.Page, pageID, lang, mode string) {
	issues := builder.DiagnosePage(page)
	if len(issues) == 0 {
		return
	}
	for _, issue := range issues {
		entry := logger.SceneCtx("build", ctx).
			With("page_id", pageID).
			With("lang", lang).
			With("mode", mode).
			With("node_id", issue.NodeID).
			With("node_type", issue.NodeType).
			With("path", issue.Path).
			With("severity", issue.Severity).
			With("total", len(issues))
		// message 作为日志正文输出，避免与 zap 的 message 键重复。
		if issue.Severity == builder.SeverityIncomplete {
			entry.Info(issue.Message)
			continue
		}
		entry.Warn(issue.Message)
	}
}
