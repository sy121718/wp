# 新增内置组件指南

组件边界见[构建器技能](../.agents/skills/builder-components/SKILL.md)。先运行[最小提示组件](../pkg/builder/control_roundtrip_test.go)，它只在测试子进程注册，不改变正式组件目录。

```bash
go test ./pkg/builder -run '^TestRegisteredControlRoundTrip$' -count=1
```

## 示例中的四个字段

```go
type props struct {
    Text  string `json:"text" ct:"text,maxlen=30,sec=content,label=正文,placeholder=输入提示,help=简要说明" l10n:"text,maxRunes=30"`
    Image string `json:"image,omitempty" ct:"media,sec=content,label=图片" l10n:"-"`
    Mode  string `json:"mode" ct:"select,plain=普通,wide=宽幅,default=plain,sec=content,label=模式" l10n:"-"`
    Width int    `json:"width" ct:"slider,min=2,max=12,step=2,unit=px,sec=style,label=宽度,showif=mode:wide"`
}
```

Go 的 `json` 标签给出文档字段，`ct` 指定控件、分区和显隐条件，`l10n` 标记正文翻译范围。图片复用 media 控件，文档只保存图片地址。默认属性由 AtomSpec 的 DefaultProps 给出。试验把正文改成 `提示 <B>`，把宽度改成 8，再切换模式。保存的属性可为下列形状。

```json
{"text":"提示 <B>","image":"https://media.example.test/storage/wide.jpg","mode":"wide","width":8}
```

示例通过 `core.Register` 和 `core.RegisterTemplate` 注册，文档序列化后重新解析，分别编译预览与发布结果。模板只在宽幅模式输出 data-width，普通模式仍保留文档宽度，正文中的尖括号会转义。测试还写入临时发布存储，纯展示组件不会索取运行时脚本。

查看[编辑器字段入口](../pkg/builder/editor/src/js/editor/methods/controls/base.ts)了解通用控件如何消费元数据。焦点、指针拖动和暂未完成的数字输入留在 TS，保存后再检查文档里的数字。示例用既有控件即可。访客需要点击轮播、灯箱等行为时，再看[图集](../pkg/builder/components/gallery/)的增强声明和触发条件。分别验证不启用、单个启用、多处复用时的脚本请求。

## 创建与验收

用[生成器](../cmd/make-component/main.go)创建实际组件，按需加 `-ext` 放到应用扩展目录，或加 `-interactive` 生成增强脚本。按生成结果修改 Go 属性和注册、Jet 模板与 CSS。新增界面词条时参照[词库维护流程](i18n-l10n-upgrade.md)。

```bash
go run ./cmd/make-component -display "提示" -hint "提示文字" callout
go run ./cmd/assetbuild
go run ./cmd/workbench-contracts
go run ./cmd/assetbuild
go run ./cmd/workbench-contracts -check
go run ./cmd/assetbuild -check
bash scripts/check-ts-typecheck.sh
bash scripts/check-components-generated.sh
```

[浏览器环境与契约检查](frontend-typescript.md)配置好后，下面的真实工作台用例覆盖图集和富文本。仅测试注册的提示组件由上面的 Go 用例验证。

```bash
GOWP_EDITOR_BROWSER=1 go test ./internal/module/workbench/inbound/http \
  -run '^TestEditor(Media|Text)PolishBrowser$' -count=1 -v
```
