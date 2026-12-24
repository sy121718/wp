package builder

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
)

func TestRegisteredControlRoundTrip(t *testing.T) {
	// 登记和 Schema 首次生成均为进程级操作。使用独立进程复现启动顺序，避免污染生产目录的其它测试。
	if os.Getenv("GOWP_TEST_CONTROL_CHILD") != "1" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRegisteredControlRoundTrip$")
		cmd.Env = append(os.Environ(), "GOWP_TEST_CONTROL_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	const kind = "sample.callout"
	type props struct {
		Text  string `json:"text" ct:"text,maxlen=30,sec=content,label=正文,placeholder=输入提示,help=简要说明" l10n:"text,maxRunes=30"`
		Image string `json:"image,omitempty" ct:"media,sec=content,label=图片" l10n:"-"`
		Mode  string `json:"mode" ct:"select,plain=普通,wide=宽幅,default=plain,sec=content,label=模式" l10n:"-"`
		Width int    `json:"width" ct:"slider,min=2,max=12,step=2,unit=px,sec=style,label=宽度,showif=mode:wide"`
	}
	widget := core.Atom[props]{Spec: core.AtomSpec[props]{TypeName: kind, DisplayName: "提示", Hint: "提示文字", PaletteCategory: core.PaletteCategoryBasic, DefaultProps: map[string]any{"mode": "plain", "width": 4, "text": "正文"}}}
	core.Register(widget, func(node *core.Node, top bool, ctx *core.RenderContext) (*core.NodeView, error) {
		return core.AtomViewOf(node, top, ctx, kind, "callout", nil, func(p *props) props { return *p })
	})
	core.RegisterTemplate("callout", `<aside class="{{ .Classes }}"{{if .V.Mode == "wide"}} data-width="{{ .V.Width }}"{{end}}>{{ .V.Text }}{{if .V.Image}}<img src="{{ safeURL(.V.Image) }}" alt="">{{end}}</aside>`)
	palette, err := ComponentPalette()
	if err != nil {
		t.Fatal(err)
	}
	item := palette[kind]
	schemas, err := ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	var fields []core.ControlSchema
	if err = json.Unmarshal(schemas[kind], &fields); err != nil || len(fields) != 4 {
		t.Fatalf("属性定义: %s %v", schemas[kind], err)
	}
	text, image, mode, width := fields[0], fields[1], fields[2], fields[3]
	if image.Key != "image" || image.Kind != "media" || image.DynamicKind != "image" || image.Section != "content" || image.Label != "图片" {
		t.Fatalf("图片控件元数据缺失: %+v", image)
	}
	if text.DynamicKind != "text" || text.Label != "正文" || text.MaxLen != 30 || text.Placeholder != "输入提示" || text.Help != "简要说明" || mode.Default != item.DefaultProps["mode"] || len(mode.Options) != 2 || width.Section != "style" || width.Min != 2 || width.Max != 12 || width.Step != 2 || width.Unit != "px" || core.ShowIfVisible(width.ShowIf, map[string]string{"mode": "plain"}) || !core.ShowIfVisible(width.ShowIf, map[string]string{"mode": "wide"}) {
		t.Fatalf("属性元数据缺失: %s", schemas[kind])
	}
	set := crosscheckSet(t)
	values := item.DefaultProps
	store := publish.LocalStore{Root: t.TempDir()}
	for _, stage := range []string{"plain", "wide"} {
		url := "https://media.example.test/storage/" + stage + ".jpg"
		values[image.Key] = url
		values[mode.Key] = stage
		values[text.Key] = "提示 <B>"
		values[width.Key] = 8
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		page := Page{Root: []*core.Node{{ID: "notice", Type: item.Type, Props: raw}}}
		page.Settings.Layout.Mode = "full"
		saved, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		reloaded, err := ParsePage(saved)
		if err != nil {
			t.Fatal(err)
		}
		values = nil
		if err := json.Unmarshal(reloaded.Root[0].Props, &values); err != nil || values[image.Key] != url {
			t.Fatalf("重载后图片地址不一致: %s %v", reloaded.Root[0].Props, err)
		}
		for _, phase := range []CompileMode{CompileModePreview, CompileModePublish} {
			cp, err := Compile(reloaded, WithComponentSet(set), WithCompileMode(phase))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := RenderDocumentWithRuntime(cp, func(string) (string, error) { t.Fatal("纯展示组件不应引入脚本"); return "", nil })
			if err != nil || !strings.Contains(doc, `<img src="`+url+`"`) || !strings.Contains(doc, "提示 &lt;B&gt;") || strings.Contains(doc, `data-width="8"`) != (stage == "wide") {
				t.Fatalf("%s %s: %v %s", phase, stage, err, cp.HTML)
			}
			if phase == CompileModePreview {
				continue
			}
			a, err := publish.NewArtifact([]byte(doc), &publish.Manifest{CanonicalPath: "/notice/", SourceID: "notice"})
			if err != nil {
				t.Fatal(err)
			}
			loc, err := store.PutArtifact(a)
			if err != nil {
				t.Fatal(err)
			}
			result, err := store.GetArtifact(loc)
			if err != nil || string(result.Entries["index.html"]) != doc {
				t.Fatalf("发布回读不一致: %v", err)
			}
		}
	}
}
