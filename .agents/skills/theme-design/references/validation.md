# 主题设计方法验证记录

本轮样本为咖啡、音频、家具三套滚动主题和一份画布生成协议样例。以下记录区分工具可运行、样例表现和设计判断。沿用项目原生组件。外部技能为本机可选工具。

| 方法 | 复现与观察 | 可复用的结论与边界 |
|---|---|---|
| ui-skills-root | ui-skills 0.2.4 的 categories 列出了 motion、interaction、accessibility 等分类 | 先用当前问题挑选方法，减少无关规则。分类可读不能证明每个条目适用 |
| ui-ux-pro-max | 产品检索 coffee roaster retail 命中 Bakery/Cafe，返回暖色和首屏建议 | 用于提出候选。用喝法、器具和冲煮路径判断是否适合，不能只按行业换色 |
| find-references | 本地 SVG 生成参考板、版本和预览，模拟剪贴板测试通过 | 来源和观察分开记。未验证联网搜图与真实系统剪贴板 |
| extract-taste | measure.mjs check 检出原始画布模板中的标题、色板与应用示例占位 | 提取参考排版和尺度时逐项核对。模板检查是负例，不代表完成品牌还原 |
| refine-taste | 本地会话提交反馈、读取、回复后回到空闲 | 保存前版与修改理由，复查同一交互。未完成全套参考图视觉拟合 |
| improve-ui | 三套主题复跑 336 个视口布局检查，脚本未发现布局异常 | 对照同一页、同一状态、同一尺寸记录差异。几何检查无法代替审美判断 |
| fixing-accessibility | 390 和 1440 像素宽打开三套主题的商品弹窗，标题无多余轮廓，Shift+Tab 可见按钮焦点，Esc 后回到商品 | 区分鼠标初始焦点和键盘操作，不全局移除轮廓。未覆盖屏幕阅读器 |
| fixing-motion-performance | 画布样本编译后，390 和 1280 像素宽检查中间帧、回滚和减弱动态效果。支持悬停时，错峰外层内的卡片抬升 6 像素 | 外层滚动轨道、内层操作反馈。无悬停设备不能依赖 hover。未做低端真机帧率基准 |

后续修改请复跑 [画布转换测试](../../../../internal/templates/static/js/editor-app/page-writer.test.cjs)、[预设隔离测试](../../../../public/test/skill/feature/design_presets_test.go) 和 [项目经验测试](../../../../public/test/ai/feature/workbench_modes_test.go)。浏览器验证要经过真实编译，不能只断言字段存在。
