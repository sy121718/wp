# 应用模板工作索引

架构、职责与验收以 [AGENTS.md](../../AGENTS.md) 为准。开发步骤见[后台 Jet 与原生交互技能](../../.agents/skills/admin-ui-jet-native/SKILL.md)，用例见[部件手册](../../docs/ui-components.md)。

## 从页面定位源码

- 从 [admin](admin/) 的页面、抽屉或局部模板追到 [公共部件](../../pkg/view/ui/templates/admin/partials/) 和 [Jet 接线](../../pkg/view/jet/)。排查缺键时对照正常、空结果和失败三种数据，区分可选键、空值和零值。取词查全局 `t` 与 [默认词库](../../public/lang/)。
- 表单与局部响应沿 [请求指南](../../docs/guide/http-and-writes.md)、[视图绑定](../../pkg/web/view_binding.go)、[共享交互](../../pkg/view/ui/src/js/ui/) 和 [应用脚本](src/js/) 定位。侧栏和操作入口对照 [资源与授权](../../docs/guide/auth-and-site-face.md)。
- 画布宿主从 [editor-app](src/js/editor-app/) 查到 [编辑器](../../pkg/builder/editor/)。选图看 [openMediaPicker](src/js/editor-app/methods/media.ts)，富文本附件查 `bindRichAttachmentPicker`。上传入口和边界见 [媒体模块](../module/media/) 与 [媒体门禁](../../public/test/architecture/media_single_source_gate_test.go)。
- 视觉令牌与交互状态查 [ui.css](../../pkg/view/ui/assets/css/ui.css) 和 [theme.css](../../pkg/view/ui/assets/css/theme.css)。排查布局可比较 1440、768、375 像素视口，分别试鼠标、滚轮、触摸与键盘，留意焦点、弹层、滚动和窄屏可达性。
- 资产合成见 [static_embed.go](static_embed.go)，真实交互用例见 [浏览器测试](static/js/ui/)。按需加载和 `interactionDebug` 调试步骤见上方技能。
