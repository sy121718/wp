package support

import (
	"context"
	"errors"
	"go_wp/pkg/lighthouse"
)

// MobileAudit 为不涉及浏览器计分的业务测试固定检测输入，仍由页面服务执行发布资格判定。
func MobileAudit(ctx context.Context, path string, html []byte) (lighthouse.Report, error) {
	if err := ctx.Err(); err != nil {
		return lighthouse.Report{}, err
	}
	if path == "" || len(html) == 0 {
		return lighthouse.Report{}, errors.New("缺少待测发布内容")
	}
	return lighthouse.Report{Scores: map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}}, nil
}
