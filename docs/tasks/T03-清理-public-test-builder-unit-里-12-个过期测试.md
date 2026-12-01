# T03 · 清理 public/test/builder/unit 里 12 个过期测试与图片报错文案

- **优先级**：P0　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：无
- **并行性**：可与 T02、T04、T06–T09 并行
- **决策状态**：✅ 已确认（边框只填宽度不填样式/颜色算合法）

## 背景与证据

`go test ./public/test/builder/unit/` 在 HEAD 上有 **15 个测试失败**（CI 的 integration job 跑 `go test ./...`，因此会拦住 CI）。
其中 3 个已修（见 [00-已完成修复.md](00-已完成修复.md) F11–F12），2 个真组件缺陷归 [T04](T04-修复-taginput-无障碍与-announcementbar-硬编码色值.md)，剩余 **10 个过期测试 + 1 处图片错误文案**在本任务处理：

| 测试 | 核实原因 | 明确做法 |
|---|---|---|
| `TestAdvancedCustomAttributes`、`TestAdvancedLinkWithID`、`TestAdvancedCustomIDDuplicate` | 提交 `55007f05a`（11-26）**有意删除**了 `customClasses`/`customId`，改为 `advanced.customCss`；旧数据被忽略 | 删除这三个测试；补一条 `advanced.customCss` 的正向/越界用例（只写声明、编译期限定到节点作用域） |
| `TestAdvancedValidateErrors` 的 `保留前缀class`、`非法class字符`、`非法ID` 三个子用例 | 同上 | 删除这三个子用例 |
| `TestAdvancedValidateErrors/边框不完整`（`{"border":{"width":"1px"}}` 期望报错） | **负责人已确认**：边框只填宽度、不填样式/颜色算合法（走默认样式与颜色兜底） | 删除该报错子用例；可在正向编译测试里补一条只填 `width` 能正常产出边框的断言 |
| `TestHeadingStaticCompile` | ① 断言 `class="sky-c-h1 custom-heading"`（`customClasses` 已删）；② 断言预设 `"textShadow": "subtle"`，该字段已在 `bc9f390e2` 改为 `textShadowX/Y/Blur/Color` 四个数值字段 | 去掉 `customClasses`；输入改用 `textShadowX/Y/Blur/Color`，期望输出按新字段重算 |
| `TestHeadingValidateErrors/非法文字阴影`（`"textShadow":"glow"`） | 预设字段已不存在，改为数值字段校验 | 改成对 `textShadowX` 等传入非法 CSS 长度值的用例 |
| `TestSpacerCompile`、`TestSpacerValidate/Advanced_非法_class` | 同 `customClasses`/`customId` 删除 | 去掉 class/id 相关断言和子用例 |
| `TestMediaFixtureTrustedBoundary` | `core.image` 升级为三端 `Sources`（`pkg/builder/components/image/image.go:35`）后去掉了 `ct:"media"`，不再经过 `core/media_props.go`（报「必须提供完整 HTTP(S) 地址；本地媒体需配置媒体基址」），而是落到 `image/jet.go:90-96`：`safeSrc(raw)` 返回空串后统一报「图片地址为空」，把「填了非法相对路径」误报成「地址为空」 | 在 `pkg/builder/components/image/jet.go:90-96` 区分：若 `p.Src.Configured()` 非空（或绑定解析出非空值），但 `safeSrc` 归一后为空，返回明确错误 `图片地址必须提供完整 HTTP(S) 地址；本地媒体需配置媒体基址`（**不包装 `ErrIncompleteNode`**，与 `pkg/builder/media_fixture_test.go:91-95` 的判据保持一致） |

## 做什么

1. 按上表逐项修改。
2. 每处理完一个测试文件，单独运行 `go test ./public/test/builder/unit/ -run '<测试名>' -count=1` 与 `go test ./pkg/builder/... -run 'Image|Media'`。
3. 全部改完后跑整包确认。

## 涉及文件

- `public/test/builder/unit/advanced_test.go`、`heading_test.go`、`spacer_test.go`、`media_fixture_test.go`
- `pkg/builder/components/image/jet.go`（仅限上表最后一行错误文案区分）

## 验收（全部满足才算完成）

- `go test ./public/test/builder/unit/ -count=1` 中，除 T04 负责的 `TestComponentA11yAudit`、`TestComponentColorsFollowTheme` 外全部通过（若 T04 已完成则整包 100% 通过）。
- `go test ./pkg/builder/ ./pkg/builder/components/image/ -count=1` 全部通过。
- 提交说明里逐条列出删除/改写的测试及对应历史提交号。

---
通用要求见 [README.md](README.md)。
