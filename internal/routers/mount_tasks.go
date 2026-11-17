package routers

// startTasks 登记队列处理器并按顺序交出后台循环；启动与停止仍由应用生命周期负责。
func (m *moduleSet) startTasks(a *assembly) {
	m.media.RegisterTaskHandlers(a.db)
	m.webhooks.RegisterTaskHandlers(a.db)
	m.mail.RegisterTaskHandlers(a.db)
	a.tasks = append(a.tasks, m.analytics.Tasks()...)
	a.tasks = append(a.tasks, m.members.Tasks()...)
	a.tasks = append(a.tasks, m.plugins.Tasks()...)
	a.tasks = append(a.tasks, m.admin.Tasks()...)
	a.tasks = append(a.tasks, m.builds.Tasks()...)
	a.tasks = append(a.tasks, m.mail.Tasks()...)
	a.tasks = append(a.tasks, m.webhooks.Tasks()...)
	a.tasks = append(a.tasks, m.media.Tasks()...)
	a.tasks = append(a.tasks, m.pageMod.Tasks()...)
	a.tasks = append(a.tasks, m.presentations.Tasks()...)
	a.tasks = append(a.tasks, m.orders.Tasks()...)
	// product.outbox 消费依赖失效事件，排在其它任务之后启动。
	a.tasks = append(a.tasks, m.products.Tasks()...)
}
