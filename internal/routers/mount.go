package routers

import (
	"strings"

	"go_wp/config"
)

// mountModules 按“构造 → 回接 → 挂载 → 启动任务”四段装配全部模块。
// 各阶段的清单分别见 mount_construct.go / mount_link.go / mount_setup.go / mount_tasks.go。
func (a *assembly) mountModules() {
	cfg, err := config.GetViper()
	if err != nil {
		panic(err)
	}
	m := &moduleSet{}
	m.construct(a, a.db, cfg.GetString("app.secret"), cfg.GetString("app.name"))
	m.link(a)
	m.setup(strings.EqualFold(cfg.GetString("server.mode"), "debug"))
	m.startTasks(a)
}
