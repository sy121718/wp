# 第三方角色与技能来源

## 角色底稿

- `wshobson/agents`，commit `42203085cfc5736204bf0f6d436dff7e1da0bf3f`，MIT
  - `plugins/ui-design/agents/ui-designer.md` → `.claude/agents/admin-ui-designer.md`
  - `plugins/ui-design/agents/design-system-architect.md` → `.claude/agents/design-system-architect.md`
- `VoltAgent/awesome-claude-code-subagents`，commit `ed74d115b7fb7026a22a4f816a8e3250f425e3b4`，MIT
  - `categories/01-core-development/ui-designer.md`
  - `categories/08-business-product/product-manager.md`
  - `categories/08-business-product/ux-researcher.md`
  - 以上作为 `admin-product-designer` 的参考底稿，未原样复制。

角色文件已按本项目的 Go + Jet + 原生 HTML / CSS / TypeScript、只读边界与中文输出要求重写，不保留原项目的 React / Tailwind 默认假设。

## 技能

- `wshobson/agents`（MIT）
  - `plugins/ui-design/skills/design-system-patterns`
  - `plugins/ui-design/skills/visual-design-foundations`
  - `plugins/ui-design/skills/interaction-design`
  - `plugins/ui-design/skills/responsive-design`
  - `plugins/ui-design/skills/accessibility-compliance`

技能复制后在 `SKILL.md` 开头加入“本项目适配”说明，其余内容保持原样。

## 已审查但未安装

- `bergside/awesome-design-md-skills`：主要是 60 套品牌风格皮肤，不是流程型设计技能；待视觉方向确定后按需引入一套。
- `wshobson/agents` 的 `web-component-design` 与 `mobile-*` 技能：React / 原生移动端专用，与本项目技术栈不符。
