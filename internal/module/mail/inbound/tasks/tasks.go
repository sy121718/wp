package mailtasks

import (
	"context"

	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出邮件的保留期清理与自动化推进两个周期任务。
func Tasks(svc *mailservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "mail.retention", Start: func(ctx context.Context) func() {
			return mailservice.StartMailRetentionScheduler(ctx, svc)
		}},
		{Name: "mail.automation", Start: func(ctx context.Context) func() {
			return mailservice.StartMailAutomationScheduler(ctx, svc)
		}},
	}
}
