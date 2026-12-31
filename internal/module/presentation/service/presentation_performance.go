package presentationservice

import (
	"context"
	"fmt"

	presentationenums "go_wp/internal/module/presentation/enums"
)

// 在提交事务和访问面路径锁前逐语种检查。错误只保留分类、语种和站内路径。
func (s *Service) requireArtifact(ctx context.Context, path, lang string, html []byte) error {
	report, err := s.artifactAudit.Inspect(ctx, path, html)
	if err == nil && report.Passed {
		return nil
	}
	key := presentationenums.ErrPageAudit
	if err == nil {
		key = presentationenums.ErrAuditAssets
	}
	return &publishInputError{err: fmt.Errorf("%w [%s] %s", presentationenums.Err(key), lang, path)}
}
