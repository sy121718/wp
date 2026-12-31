package support

import (
	"context"
	"errors"
	"go_wp/pkg/pageaudit"
)

// MobileAudit 为不涉及成品检查的业务测试固定检测输入，仍由页面服务执行发布资格判定。
func MobileAudit(ctx context.Context, path string, html []byte) (pageaudit.Report, error) {
	if err := ctx.Err(); err != nil {
		return pageaudit.Report{}, err
	}
	if path == "" || len(html) == 0 {
		return pageaudit.Report{}, errors.New("缺少待测发布内容")
	}
	return pageaudit.Report{Passed: true, Checks: 1, HTMLBytes: len(html), Issues: []pageaudit.Issue{}}, nil
}
