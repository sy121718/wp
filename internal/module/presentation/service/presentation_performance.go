package presentationservice

import (
	"context"
	"errors"
	"fmt"

	pipeline "go_wp/internal/builder/publish"
	presentationenums "go_wp/internal/module/presentation/enums"
)

// 逐个检查正式编译的语种。这里尚未进入提交事务和访问面路径锁。
// 失败记录只保留站内路径、语种和分类分，不写入 HTML 或检测器原始错误。
func (s *Service) requireMobile(ctx context.Context, path, lang string, html []byte) error {
	report, err := pipeline.InspectMobile(ctx, s.mobileAudit, path, html)
	if err == nil {
		err = report.Rejection()
	}
	if err == nil {
		return nil
	}
	key := presentationenums.ErrMobileAudit
	switch {
	case errors.Is(err, pipeline.ErrMobileBusy):
		key = presentationenums.ErrMobileBusy
	case errors.Is(err, pipeline.ErrMobileAssets):
		key = presentationenums.ErrMobileAssets
	case errors.Is(err, pipeline.ErrMobileScore):
		key = presentationenums.ErrMobileScore
	}
	cause := fmt.Errorf("%w [%s] %s", presentationenums.Err(key), lang, path)
	if report != nil {
		cause = fmt.Errorf("%w %v", cause, report.Scores)
	}
	return &publishInputError{err: cause}
}
