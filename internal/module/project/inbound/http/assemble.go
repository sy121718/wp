package projecthttp

import (
	"context"

	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/wiring"
)

// Assemble 是 project 模块的装配入口：构造本模块、挂自己的路由、把能力交出去。
func Assemble(caps *wiring.Caps) {
	dict := wiring.Must[sysconfigcontract.DictReader](caps, wiring.KeySysConfigDict)
	svc := SetupProjectRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps), dict)
	caps.Provide(projectcontract.CapProjectService, svc)

	// 启动期一次：为没有主题的工程补默认主题，失败只记日志，不阻断启动。
	caps.AddTasks(lifecycle.BackgroundTask{Name: "project.default-themes", Start: func(ctx context.Context) func() {
		fixed, err := svc.EnsureDefaultThemes(ctx)
		if err != nil {
			logger.Scene("init").Error(err, "默认主题补齐失败（不阻断启动）")
		} else if fixed > 0 {
			logger.Scene("init").With("count", fixed).Info("已为无主题工程补默认主题（后台风格色值）")
		}
		return nil
	}})
}
