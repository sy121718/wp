package workbenchhttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"golang.org/x/net/html"
)

// TestEditorBridgeFieldEditIsWired 守「表格文字在画布内就地编辑」的接线。
//
// 用户报告：表格的行列和文字只能在左侧面板改，画布上点不进去。表格产物先要有
// 字段标记（见 table 包的模板用例），桥接层再据此进入编辑并发 wb-edit-field。
// 判据分三处，缺一处这条链路就断：
//  1. 双击分支里字段判定必须**先于**文本叶节点白名单（td/th/caption 不在白名单里）；
//  2. 字段编辑走的消息是 wb-edit-field，且带 field 路径（父窗口按路径落 props）；
//  3. 产物已重新生成（否则画布加载的还是旧脚本）。
func TestEditorBridgeFieldEditIsWired(t *testing.T) {
	src := editorBridgeAuthorSource(t)

	for _, want := range []string{
		"var fieldEl = dblEl.closest('[data-wb-field]')",
		"startFieldEdit(fieldEl, found)",
		"send('wb-edit-field'",
		"field: field",
		"value: next",
		"target.setAttribute('contenteditable', 'plaintext-only')",
		"if (!target.textContent) target.innerHTML = '<br>'",
		// 「编辑文本」入口不能在表格上变成死按钮：它必须派发到字段标记上。
		"function enterTextEdit(id: string): void {",
		"el.querySelector('[data-wb-field]')",
		"enterTextEdit(id || '')",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("桥接源码缺少 %q：画布内改表格文字的链路断了", want)
		}
	}

	fieldAt := strings.Index(src, "startFieldEdit(fieldEl, found)")
	leafAt := strings.Index(src, "^(H[1-6]|P|A|BUTTON|BLOCKQUOTE|SPAN)$")
	if fieldAt < 0 || leafAt < 0 || fieldAt > leafAt {
		t.Fatal("字段判定必须排在文本叶节点白名单之前：td/th/caption 不在白名单里，顺序颠倒会直接 return")
	}

	// 表格字段编辑的边界：Esc 放弃、回车保存、换行归一。
	block := src[strings.Index(src, "function normalizeFieldText"):]
	if end := strings.Index(block, "// 1) 双击就地编辑"); end > 0 {
		block = block[:end]
	}
	for _, want := range []string{
		"if (e.key === 'Escape') { e.preventDefault(); finish(false); }",
		"if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); target.blur(); }",
		"replace(/\\s+/g, ' ')",
	} {
		if !strings.Contains(block, want) {
			t.Fatalf("字段编辑块缺少 %q", want)
		}
	}
	// 字段编辑不能复用文本消息：父窗口那条分支只认单一 text prop，会把 cells 覆盖成一个字符串。
	if strings.Contains(block, "wb-edit-text") {
		t.Fatal("字段编辑块里出现了 wb-edit-text：父窗口会按 textFieldOf 覆盖整个节点的文本 prop")
	}

	if !strings.Contains(editorBridgeJSSource, "wb-edit-field") {
		t.Fatal("嵌入的桥接产物里没有 wb-edit-field：改了 .ts 后要跑 go run ./cmd/assetbuild")
	}
}

// fieldBrowserDriver 在真实 DOM 里跑一遍三处字段编辑：单元格保存、表头 Esc 放弃、标题保存。
// 结果写进 <pre id="out">，由用例读 --dump-dom 断言。
const fieldBrowserDriver = `
window.__msgs = [];
window.addEventListener('message', function (e) {
  var d = e.data;
  if (!d) return;
  if (d.type === 'wb-bridge-hello') { window.postMessage({wb: 'editor-bridge', v: 1, token: 'test-token', type: 'wb-bridge-init'}, '*'); return; }
  if (d.type === 'wb-bridge-ready' || d.type === 'wb-bridge-init') return;
  if (d.wb === 'editor-bridge' && d.type) window.__msgs.push(d);
});
window.postMessage({wb: 'editor-bridge', v: 1, token: 'test-token', type: 'wb-bridge-init'}, '*');
function fire(el, type, init) { el.dispatchEvent(new (type === 'keydown' ? KeyboardEvent : MouseEvent)(type, Object.assign({bubbles: true, cancelable: true}, init))); }
try {
  var cell = document.querySelector('[data-wb-field="cell:0:1"]');
  fire(cell, 'dblclick', {});
  var cellEditable = cell.getAttribute('contenteditable');
  cell.textContent = '改过的单元格';
  cell.dispatchEvent(new Event('blur'));
  var cellAfter = cell.getAttribute('contenteditable');

  var header = document.querySelector('[data-wb-field="header:1"]');
  var headerBefore = header.textContent;
  fire(header, 'dblclick', {});
  header.textContent = '不该保存的表头';
  fire(header, 'keydown', {key: 'Escape'});

  var caption = document.querySelector('[data-wb-field="caption"]');
  fire(caption, 'dblclick', {});
  caption.textContent = '改过的标题';
  caption.dispatchEvent(new Event('blur'));

  var result = {
    cellEditable: cellEditable,
    cellAfter: cellAfter,
    headerBefore: headerBefore,
    headerAfter: header.textContent,
    messages: window.__msgs
  };
  // postMessage 是异步投递：同步读 __msgs 永远为空，等一个任务周期再落结果。
  setTimeout(function () {
    result.messages = window.__msgs;
    document.getElementById('out').textContent = JSON.stringify(result);
  }, 300);
} catch (err) {
  document.getElementById('out').textContent = 'ERR:' + (err && err.message ? err.message : String(err));
}
`

// fieldBrowserHarness 把真实编译产物 + 真实桥接脚本装进一个静态页。
func fieldBrowserHarness(t *testing.T, doc, driver string) string {
	t.Helper()
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("解析草稿失败: %v", err)
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set))
	if err != nil {
		t.Fatalf("编译表格草稿失败: %v", err)
	}
	rendered, err := builder.RenderDocument(compiled)
	if err != nil {
		t.Fatalf("渲染表格草稿失败: %v", err)
	}
	// RenderDocument 已经是完整页面：把输出容器、真实桥接脚本与驱动脚本一起插到它的 </body> 之前，
	// 顺序即执行顺序 —— 桥接先挂监听，驱动脚本随后触发手势。
	bridge := editorBridgeScriptTag(editorBridgeScriptFor(func(_, fallback string) string { return fallback }))
	inject := "<pre id=\"out\"></pre>" + bridge + "<script>" + driver + "</script>"
	idx := strings.LastIndex(rendered, "</body>")
	if idx < 0 {
		t.Fatalf("渲染产物没有 </body>：%s", rendered)
	}
	return rendered[:idx] + inject + rendered[idx:]
}

// TestEditorBridgeFieldEditInBrowser 用真实浏览器跑一次画布内编辑。
//
// 只断言字符串等于没测：双击要真的进入 contenteditable、保存要真的发出 wb-edit-field、
// Esc 要真的还原原文。这里用本机 Chromium 的 --headless=new --dump-dom 驱动，
// 没有浏览器时跳过（不制造假绿）。
func TestEditorBridgeFieldEditInBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		if chromium, err2 := exec.LookPath("chromium"); err2 == nil {
			chrome = chromium
		} else {
			t.Skip("没有 Chromium：跳过画布内编辑的浏览器验证")
		}
	}
	fixtureDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"tbl","type":"core.table","props":{"caption":"数据表格","headers":["列一","列二"],"rows":[["A","B"],["C","D"]]}}]}`
	harness := fieldBrowserHarness(t, fixtureDoc, fieldBrowserDriver)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(harness))
	}))
	defer server.Close()

	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--virtual-time-budget=4000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatalf("Chromium 执行失败: %v", err)
	}
	// 桥接会把 data-sky-id/draggable 挂到 <pre id="out"> 上，所以按 id 匹配而不是整串相等。
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	payload := html.UnescapeString(strings.TrimSpace(m[1]))
	if strings.HasPrefix(payload, "ERR:") {
		t.Fatalf("驱动脚本报错: %s", payload)
	}

	var got struct {
		CellEditable string `json:"cellEditable"`
		CellAfter    string `json:"cellAfter"`
		HeaderBefore string `json:"headerBefore"`
		HeaderAfter  string `json:"headerAfter"`
		Messages     []struct {
			Type  string `json:"type"`
			ID    string `json:"id"`
			Field string `json:"field"`
			Value string `json:"value"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, payload)
	}

	if got.CellEditable != "plaintext-only" {
		t.Errorf("双击单元格后 contenteditable=%q，预期 plaintext-only（没进入编辑态）", got.CellEditable)
	}
	// getAttribute 在属性被移除后返回 null（JSON 里是 null，解到 string 即空串）。
	if got.CellAfter != "" {
		t.Errorf("保存后单元格仍带 contenteditable=%q", got.CellAfter)
	}
	if got.HeaderBefore != got.HeaderAfter {
		t.Errorf("Esc 没有还原表头：%q → %q", got.HeaderBefore, got.HeaderAfter)
	}

	// 只该有两条消息：单元格保存 + 标题保存；Esc 放弃的表头不能出现在里面。
	fields := map[string]string{}
	for _, m := range got.Messages {
		if m.Type != "wb-edit-field" {
			t.Errorf("意外的消息类型 %q（字段编辑不能发 wb-edit-text）", m.Type)
			continue
		}
		if m.ID != "tbl" {
			t.Errorf("消息 id=%q，预期 tbl", m.ID)
		}
		fields[m.Field] = m.Value
	}
	if len(got.Messages) != 2 || len(fields) != 2 {
		t.Fatalf("消息数量 %d（去重字段 %d），预期 2 条：%+v", len(got.Messages), len(fields), got.Messages)
	}
	if fields["cell:0:1"] != "改过的单元格" {
		t.Errorf("单元格字段值 %q，预期「改过的单元格」", fields["cell:0:1"])
	}
	if fields["caption"] != "改过的标题" {
		t.Errorf("标题字段值 %q，预期「改过的标题」", fields["caption"])
	}
	if _, ok := fields["header:1"]; ok {
		t.Error("Esc 放弃的表头仍被回写")
	}

	// 产物里的字段标记必须真实存在于编译结果中（不是测试自己拼的）。
	for _, want := range []string{`data-wb-field="cell:0:1"`, `data-wb-field="caption"`} {
		if !strings.Contains(harness, want) {
			t.Errorf("编译产物缺少 %s", want)
		}
	}
}
