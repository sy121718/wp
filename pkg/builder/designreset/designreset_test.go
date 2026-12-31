package designreset

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

const fixture = `{
 "settings":{"themeOverride":{"colors":{"primary":"#111","accent":"#bbb"},"typography":{"body":{"fontSize":"18px"},"customFonts":[{"url":"/font.woff2","family":"Studio"}]},"button":{"radius":"3px"},"motion":{"defaultHover":"lift","defaultEntrance":"pop-in","scrollRevealDefault":false}},"base":{"backgroundColor":"#eef","backgroundImage":"/hero.jpg"},"structureOverride":{"headerTemplateId":"banner"}},
 "root":[{"type":"core.container","id":"banner","props":{"layout":{"engine":"grid","grid":{"columns":{"desktop":4},"rowGap":{"desktop":"12px"}}},"advanced":{"interaction":{"entrance":"fade-in-up","hoverEffect":"scale","scrollStory":"zoom","cursorText":"点此"},"customCss":"margin:1px","hideOn":{"tablet":true},"workflow":{"action":"submit"},"position":{"desktop":"relative"},"color":{"desktop":"#222","mobile":"#fff"},"fontSize":{"desktop":"12px"},"padding":{"desktop":{"left":"4px"}}}},
 "children":[{"type":"core.button","id":"go","props":{"text":"去购物","action":"internal","value":"/shop","holdMs":300,"variant":"outline","icon":{"url":"/icon.svg","hoverShift":"3px"},"advanced":{"shadow":"sm","radius":{"desktop":{"topLeft":"6px"}}}},"bindings":{"text":{"field":"name"}},"actions":{"tap":{"id":"ref"}}}]},
 {"type":"core.nav","id":"nav","props":{"items":[{"label":"Home","url":"/","color":"data","panelKey":"shop"}],"panels":[{"key":"shop"}],"color":{"desktop":"#ABC"},"other":9007199254740993}}],
 "editor":{"guides":{"mobile":[]}}
}`

func mark(t *testing.T, raw, origin string) []byte {
	t.Helper()
	out, err := Mark([]byte(raw), origin)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func run(t *testing.T, raw []byte, opt Options) ([]byte, Report) {
	t.Helper()
	out, r, err := Apply(raw, opt)
	if err != nil {
		t.Fatal(err)
	}
	again, r2, err := Apply(raw, opt)
	if err != nil || !bytes.Equal(out, again) || !reflect.DeepEqual(r, r2) {
		t.Fatalf("重复接管结果不确定 %v", err)
	}
	return out, r
}

func TestSmartResetAndManualProtection(t *testing.T) {
	raw := mark(t, fixture, "import")
	opt := Options{Mode: "smart"}
	old, r := run(t, []byte(fixture), opt)
	if string(old) != fixture || r.Changed != 0 || r.Unknown == 0 {
		t.Fatalf("未知来源未保护 %+v", r)
	}
	if b, r := run(t, raw, Options{Mode: "fill"}); !bytes.Equal(raw, b) || r.Changed != 0 {
		t.Fatal("补齐默认值不应写入文档")
	}
	edited := bytes.Replace(raw, []byte("#111"), []byte("#999"), 1)
	edited = bytes.Replace(edited, []byte("#222"), []byte("#666"), 1)
	fresh := mark(t, string(edited), "ai")
	draft, err := Reconcile(raw, fresh)
	if err != nil {
		t.Fatal(err)
	}
	// 即使用户改回原值，也不能因浏览器重送旧来源而夺回手动属性。
	restored, err := Reconcile(draft, raw)
	if err != nil {
		t.Fatal(err)
	}
	result, report := run(t, restored, opt)
	if report.Protected != 2 || report.Unknown != 0 || report.Changed == 0 || report.Components != 3 {
		t.Fatalf("来源计数错误 %+v", report)
	}
	for _, c := range report.Changes {
		if c.Source != "import" || !strings.HasPrefix(c.Path, "/") {
			t.Fatal(c)
		}
	}
	for _, want := range []string{"#111", "#222", "#fff", "customCss", "grid", "holdMs", "点此", "workflow", "panelKey", "headerTemplateId", "guides", "/hero.jpg", "/font.woff2", "9007199254740993"} {
		if !bytes.Contains(result, []byte(want)) {
			t.Fatalf("误清洗 %q: %s", want, result)
		}
	}
	for _, gone := range []string{"#bbb", "lift", "pop-in", "scrollRevealDefault", "hoverEffect", "scrollStory", "variant", "shadow", "fontSize"} {
		if bytes.Contains(result, []byte(gone)) {
			t.Fatalf("未清洗 %q: %s", gone, result)
		}
	}
	if b, r := run(t, result, opt); !bytes.Equal(b, result) || r.Changed != 0 {
		t.Fatal("第二次清洗必须幂等")
	}
}

func TestResetAllowlistAndModes(t *testing.T) {
	data := mark(t, fixture, "ai")
	if out, r := run(t, data, Options{Mode: "smart", ImportedOnly: true}); !bytes.Equal(out, data) || r.Changed != 0 {
		t.Fatal("限定导入时错误清洗 AI")
	}
	out, r := run(t, data, Options{Mode: "smart", ComponentTypes: []string{"core.button"}})
	if r.Components != 1 || !bytes.Contains(out, []byte("#111")) || bytes.Contains(out, []byte("variant")) || !bytes.Contains(out, []byte("去购物")) {
		t.Fatal(string(out))
	}
	out, r = run(t, []byte(fixture), Options{Mode: "custom", Groups: []string{"responsive", "spacing", "css", "layout"}})
	for _, k := range []string{"#fff", "customCss", "position", "padding", "rowGap"} {
		if bytes.Contains(out, []byte(k)) {
			t.Fatal(k, string(out))
		}
	}
	for _, k := range []string{"#222", "hideOn", "columns", "engine", "variant"} {
		if !bytes.Contains(out, []byte(k)) {
			t.Fatal(k, string(out))
		}
	}
	out, r = run(t, []byte(fixture), Options{Mode: "full", Groups: groups})
	if r.Components != 3 || bytes.Contains(out, []byte("designOrigins")) {
		t.Fatalf("%s %+v", out, r)
	}
	for _, want := range []string{"text", "action", "/shop", "holdMs", "/icon.svg", "bindings", "actions", "panelKey", "workflow", "hideOn", "/hero.jpg", "/font.woff2", "headerTemplateId", "columns", "9007199254740993"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Fatal(want, string(out))
		}
	}
	if !json.Valid(out) {
		t.Fatal("损坏的 JSON")
	}
}

func TestIdentityTracksMovesWithoutClaimingCopies(t *testing.T) {
	src := mark(t, `{"root":[{"id":"a","type":"core.heading","props":{"advanced":{"color":{"desktop":"#aa1"}}}}]}`, "import")
	moved := bytes.Replace(src, []byte(`"root":[`), []byte(`"root":[{"id":"b","type":"core.heading","props":{"advanced":{"color":{"desktop":"#aa1"}}}},`), 1)
	_, r := run(t, moved, Options{Mode: "smart"})
	if r.Unknown != 1 || r.Changed != 1 || r.Changes[0].NodeID != "a" || r.Changes[0].Path != "/root/1/props/advanced/color/desktop" {
		t.Fatal(r)
	}
	normal, err := Reconcile(nil, src)
	if err != nil || bytes.Contains(normal, []byte("designOrigins")) {
		t.Fatalf("伪造来源未清除 %v", err)
	}
}

func TestInvalidOptionsAndEscapedPaths(t *testing.T) {
	for _, opt := range []Options{{Mode: "unknown"}, {Mode: "custom"}, {Mode: "full", Groups: []string{"actions"}}, {Mode: "smart", ComponentTypes: []string{"*"}}} {
		if _, _, err := Apply([]byte(fixture), opt); err == nil {
			t.Fatalf("接受非法选项 %+v", opt)
		}
	}
	if _, err := Mark([]byte(fixture), "manual"); err == nil {
		t.Fatal("接受了错误的来源")
	}
	if _, err := Mark([]byte("{"), "import"); err == nil {
		t.Fatal("接受了错误的文档")
	}
	raw := []byte(`{"settings":{"themeOverride/colors/primary":"a"},"root":[{"type":"core.nav","id":"a","props":{"advanced/color/desktop":"b","items":[{"color":"business"}]}}]}`)
	if b, r := run(t, raw, Options{Mode: "full"}); r.Changed != 0 || !bytes.Equal(raw, b) {
		t.Fatal("任意键被作为表现路径处理")
	}
}

func TestBoxedLayoutRemainsValidWhenRemovingAllGroups(t *testing.T) {
	raw := []byte(`{"settings":{"layout":{"mode":"boxed","maxWidth":"1200px","safePadding":{"desktop":"20px","mobile":"10px"}}},"root":[]}`)
	out, r := run(t, raw, Options{Mode: "full", Groups: Groups()})
	if r.Changed != 2 || !bytes.Contains(out, []byte(`"mode":"boxed"`)) || !bytes.Contains(out, []byte(`"maxWidth":"1200px"`)) || bytes.Contains(out, []byte("safePadding")) {
		t.Fatalf("必需的版心结构不完整 %s", out)
	}
}
