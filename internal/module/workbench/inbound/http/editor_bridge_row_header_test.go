package workbenchhttp

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// rowHeaderDriver 双击左侧表头的行标题（th[scope=row]）并保存，把结果与消息写进 out。
const rowHeaderDriver = `window.__msgs = [];
window.addEventListener("message", function (e) {
  var d = e.data;
  if (!d) return;
  if (d.type === "wb-bridge-hello") { window.postMessage({wb: "editor-bridge", v: 1, token: "test-token", type: "wb-bridge-init"}, "*"); return; }
  if (d.type === "wb-bridge-ready" || d.type === "wb-bridge-init") return;
  if (d.wb === "editor-bridge" && d.type) window.__msgs.push(d);
});
window.postMessage({wb: "editor-bridge", v: 1, token: "test-token", type: "wb-bridge-init"}, "*");
function fire(el, type) { el.dispatchEvent(new MouseEvent(type, {bubbles: true, cancelable: true})); }
try {
  var rowHeader = document.querySelector("th[scope=\"row\"]");
  var before = rowHeader.textContent;
  fire(rowHeader, "dblclick");
  var editable = rowHeader.getAttribute("contenteditable");
  rowHeader.textContent = "改过的行标题";
  rowHeader.dispatchEvent(new Event("blur"));
  var result = { before: before, editable: editable, after: rowHeader.textContent, messages: [] };
  setTimeout(function () { result.messages = window.__msgs; document.getElementById("out").textContent = JSON.stringify(result); }, 300);
} catch (err) {
  document.getElementById("out").textContent = "ERR:" + (err && err.message ? err.message : String(err));
}`

// TestEditorBridgeRowHeaderEditInBrowser 守「表头放左侧后，画布内仍能改行标题」。
//
// 行标题的字段路径刻意复用 cell:<r>:0 —— 它的数据来源就是 props.rows[r][0]，
// 复用同一条路径意味着画布写回不需要为左侧表头再开一套字段映射；
// 元素身份由 th[scope=row] 表达，父窗口只按路径落值。
func TestEditorBridgeRowHeaderEditInBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		if chromium, err2 := exec.LookPath("chromium"); err2 == nil {
			chrome = chromium
		} else {
			t.Skip("没有 Chromium：跳过行标题就地编辑的浏览器验证")
		}
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"tblLeft","type":"core.table","props":{"headerPosition":"left","headers":["姓名","分数"],"rows":[["阿青","90"]]}}]}`
	harness := fieldBrowserHarness(t, doc, rowHeaderDriver)
	for _, want := range []string{`<th scope="row" data-wb-field="cell:0:0">阿青</th>`, `data-wb-field="cell:0:1"`} {
		if !strings.Contains(harness, want) {
			t.Fatalf("左侧表头产物缺少 %s", want)
		}
	}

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
	m := regexp.MustCompile(`<pre[^>]*id="out"[^>]*>([\s\S]*?)</pre>`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有输出容器：\n%s", string(out))
	}
	payload := html.UnescapeString(strings.TrimSpace(m[1]))
	if strings.HasPrefix(payload, "ERR:") {
		t.Fatalf("驱动脚本报错: %s", payload)
	}

	var got struct {
		Before   string `json:"before"`
		Editable string `json:"editable"`
		After    string `json:"after"`
		Messages []struct {
			Type  string `json:"type"`
			ID    string `json:"id"`
			Field string `json:"field"`
			Value string `json:"value"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("解析浏览器输出失败: %v\n%s", err, payload)
	}

	if got.Before != "阿青" {
		t.Errorf("行标题原文 %q，预期「阿青」", got.Before)
	}
	if got.Editable != "plaintext-only" {
		t.Errorf("双击行标题后 contenteditable=%q，预期 plaintext-only（左侧表头点不进去）", got.Editable)
	}
	if got.After != "改过的行标题" {
		t.Errorf("保存后行标题 %q，预期「改过的行标题」", got.After)
	}
	if len(got.Messages) != 1 {
		t.Fatalf("消息数量 %d，预期 1 条：%+v", len(got.Messages), got.Messages)
	}
	msg := got.Messages[0]
	if msg.Type != "wb-edit-field" || msg.ID != "tblLeft" || msg.Field != "cell:0:0" || msg.Value != "改过的行标题" {
		t.Errorf("行标题回写消息不对：%+v（预期 field=cell:0:0、id=tblLeft）", msg)
	}
}
