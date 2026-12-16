# 主题与视觉令牌指南（theme_tokens）

1. **读取当前主题**：
   - 调 `GET /api/v1/themes/active?projectId=...` 获取当前激活主题的 `id`、`name` 与完整 `settings` JSON。
   - 调 `GET /api/v1/themes/export?id=<themeId>` 导出纯设置 JSON。
2. **套用预设 vs 精细修改**：
   - 快速切换风格可调 `POST /api/v1/themes/preset`（`id` + `preset` key）；系统会在 `?dryRun=true` 阶段计算 WCAG AA 对比度告警并返回 `warnings[]`。
   - 精细调整主色、背景、字体、圆角与间距可调 `POST /api/v1/themes/update`（传入完整的修改后 `settings` 对象）；同样会在预演阶段校验结构安全与对比度告警。
3. **安全原则**：
   - 所有主题修改都需经过预演与用户确认后才正式写库；修改生效后相关页面会标记为 `stale`，需提示用户按需构建发布。
