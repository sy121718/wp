# T04 · 修复 taginput 无障碍与 announcementbar 硬编码色值

- **优先级**：P1　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：无
- **并行性**：可与 T02–T03 并行

## 背景与证据

`go test ./public/test/builder/unit/` 里有两个**真缺陷**（不是过期测试）：
1. `TestComponentA11yAudit`：`core.taginput` 的 `<input>` 没有可访问名称。`taginput.jet` 第 4 行用 `aria-label="{{ .V.Placeholder }}"`，默认属性下 placeholder 为空，于是 `aria-label=""`。
2. `TestComponentColorsFollowTheme`：`core.announcementbar` 的默认背景色是写死的 `#0d1738`（`announcementbar.go:33` 的 `DefaultProps`），不跟主题走。

## 做什么

1. taginput：给输入框一个**不依赖 placeholder** 的可访问名称。参考其它组件的做法（模板里用 `t("key","兜底")`）：新增词条（例如 `taginputlabel`，zh=添加标签、en=Add tag，记得按 T02 的方式登记），模板里 `aria-label` 取 `{{ if .V.Placeholder }}{{ .V.Placeholder }}{{ else }}{{ t("taginputlabel", "添加标签") }}{{ end }}`。
2. announcementbar：默认 `bgColor` 改成主题令牌。注意 `DefaultProps` 的值是写进文档的数据（用户可改），不是 CSS；先看测试 `public/test/builder/unit/theme_inheritance_test.go` 的判据（它扫描编译产物里的硬编码颜色），
   再决定是把默认值留空由 CSS 兜底 `var(--sky-c-primary, #2563eb)`，还是在 CSS 里用令牌兜底。**保持 `announcementbar_test.go` 里显式传入 `#0d1738` 的用例仍然通过。**
3. 给两处各补一条回归测试。

## 涉及文件

- `pkg/builder/components/taginput/taginput.jet`、`taginput_test.go`
- `pkg/builder/components/announcementbar/announcementbar.go`、`announcementbar.css`（如有）、`announcementbar_test.go`
- `public/schema/tables/sys_i18n.sql`（若新增词条）

## 验收（全部满足才算完成）

- `go test ./public/test/builder/unit/ -run 'TestComponentA11yAudit|TestComponentColorsFollowTheme' -count=1` 通过。
- `go test ./pkg/builder/components/taginput/ ./pkg/builder/components/announcementbar/` 通过。
- `bash scripts/check-component-colors.sh` 与 `bash scripts/check-i18n-keys-seeded.sh` 通过。

## 注意

- 改默认色会影响**新建**的公告条外观；已存在的文档里显式存了颜色的不受影响。

---
通用要求见 [README.md](README.md)。
