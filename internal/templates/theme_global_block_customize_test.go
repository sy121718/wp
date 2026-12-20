package templates

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

// 判据：主题设置页三个结构模板槽位（页眉 / 页脚 / 公告条）的「自定义」入口。
// 有候选内选中项 → 链接到该模板的工作台画布（/workbench?template=<id>&entityType=<type>&projectId=<pid>）；
// 无选中 / 选中项不在候选内 → 不可点击（无 href、不进 Tab 序列）。

func themeGlobalBlockPageData(t *testing.T) map[string]any {
	t.Helper()
	data := siteStructureData()
	data["ThemeName"] = "春季促销版"
	data["ProjectID"] = "p1"
	data["ThemeID"] = "t1"
	data["ThemeSettings"] = "{}"
	data["Groups"] = []map[string]any{{
		"TitleKey": "", "TitleFallback": "颜色",
		"Fields": []map[string]any{
			{"Kind": "text", "LabelKey": "", "LabelFallback": "主色", "Name": "colors.primary", "Value": "", "Options": []map[string]any{}},
		},
	}}
	data["HeaderTemplateID"] = ""
	data["FooterTemplateID"] = ""
	data["AnnouncementTemplateID"] = ""
	data["PopupTemplateID"] = ""
	data["HeaderTemplateOptions"] = []map[string]any{
		{"ID": "tpl-h", "Name": "站点页眉", "SuffixKey": "", "SuffixFallback": "", "Selected": false},
	}
	data["FooterTemplateOptions"] = []map[string]any{
		{"ID": "tpl-f", "Name": "站点页脚", "SuffixKey": "", "SuffixFallback": "", "Selected": false},
	}
	data["AnnouncementTemplateOptions"] = []map[string]any{
		{"ID": "tpl-a", "Name": "公告条", "SuffixKey": "", "SuffixFallback": "", "Selected": false},
	}
	data["PopupTemplateOptions"] = []map[string]any{
		{"ID": "tpl-p", "Name": "全站弹窗", "SuffixKey": "", "SuffixFallback": "", "Selected": false},
	}
	return data
}

func renderThemeGlobalBlockPage(t *testing.T, data map[string]any) string {
	t.Helper()
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	out, err := render(t, set, "admin/project/theme_settings", data)
	if err != nil {
		t.Fatalf("主题设置页渲染失败: %v", err)
	}
	if strings.Contains(out, "{{") {
		t.Fatalf("输出里残留模板语法字面量")
	}
	if !strings.Contains(out, "</html>") {
		t.Fatalf("页面没有渲染到布局尾部（渲染在中途中断）")
	}
	return out
}

// 每个槽位的入口宿主节点：data-block-customize="<select 的 name>"。
var themeCustomizeHostRe = regexp.MustCompile(
	`(?s)<div class="form-inline" data-block-customize="([^"]+)"[^>]*>(.*?)</div>`)

func themeCustomizeHosts(t *testing.T, out string) map[string]string {
	t.Helper()
	hosts := map[string]string{}
	for _, m := range themeCustomizeHostRe.FindAllStringSubmatch(out, -1) {
		hosts[m[1]] = m[2]
	}
	return hosts
}

func themeSelectedOption(t *testing.T, out, slot string) string {
	t.Helper()
	selRe := regexp.MustCompile(`(?s)<select id="[^"]*" name="` + regexp.QuoteMeta(slot) + `"[^>]*>(.*?)</select>`)
	m := selRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("找不到槽位 %s 的 select（提交键改名？）", slot)
	}
	o := regexp.MustCompile(`<option value="([^"]*)"\s+selected`).FindStringSubmatch(m[1])
	if o == nil {
		return ""
	}
	return o[1]
}

func TestThemeGlobalBlockCustomizeFollowsRealFields(t *testing.T) {
	data := themeGlobalBlockPageData(t)
	data["HeaderTemplateOptions"] = []map[string]any{
		{"ID": "tpl-h", "Name": "站点页眉", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
	}
	data["FooterTemplateOptions"] = []map[string]any{
		{"ID": "tpl-f", "Name": "站点页脚", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
	}
	data["AnnouncementTemplateOptions"] = []map[string]any{
		{"ID": "tpl-a", "Name": "公告条", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
	}
	data["PopupTemplateOptions"] = []map[string]any{
		{"ID": "tpl-p", "Name": "全站弹窗", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
	}

	out := renderThemeGlobalBlockPage(t, data)

	want := map[string][2]string{
		"headerTemplateId":       {"tpl-h", "header"},
		"footerTemplateId":       {"tpl-f", "footer"},
		"announcementTemplateId": {"tpl-a", "announcement"},
		"popupTemplateId":        {"tpl-p", "popup"},
	}
	hosts := themeCustomizeHosts(t, out)
	if len(hosts) != len(want) {
		t.Fatalf("四个槽位应各有一个自定义入口，实际 %d 个: %v", len(hosts), keysOfStringMap(hosts))
	}
	for slot, pair := range want {
		id, entType := pair[0], pair[1]
		body, ok := hosts[slot]
		if !ok {
			t.Fatalf("槽位 %s 缺少自定义入口（宿主节点 data-block-customize=%q 不存在）", slot, slot)
		}
		wantHref := `/workbench?template=` + id + `&amp;entityType=` + entType + `&amp;projectId=p1`
		wantHrefRaw := `/workbench?template=` + id + `&entityType=` + entType + `&projectId=p1`
		if !strings.Contains(body, wantHref) && !strings.Contains(body, wantHrefRaw) {
			t.Fatalf("槽位 %s 的自定义入口应指向选中的模板 %q，实际: %s", slot, id, body)
		}
		if !strings.Contains(body, "data-block-customize-link") || strings.Contains(body, "disabled") {
			t.Fatalf("槽位 %s 有选中项，入口应是可点击链接: %s", slot, body)
		}
		for otherSlot, otherPair := range want {
			if otherSlot != slot && strings.Contains(body, otherPair[0]) {
				t.Fatalf("槽位 %s 的入口指向了 %s 的模板: %s", slot, otherSlot, body)
			}
		}
		if got := themeSelectedOption(t, out, slot); got != id {
			t.Fatalf("槽位 %s 的选中项应是 %q，实际 %q", slot, id, got)
		}
	}
}

func TestThemeGlobalBlockCustomizeDisabledWithoutCandidate(t *testing.T) {
	cases := []struct {
		name   string
		patch  func(map[string]any)
		linked map[string][2]string
	}{
		{
			name:   "全空未选中",
			patch:  func(map[string]any) {},
			linked: map[string][2]string{},
		},
		{
			name: "仅页脚选中",
			patch: func(m map[string]any) {
				m["FooterTemplateOptions"] = []map[string]any{
					{"ID": "tpl-f", "Name": "站点页脚", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
				}
			},
			linked: map[string][2]string{"footerTemplateId": {"tpl-f", "footer"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := themeGlobalBlockPageData(t)
			tc.patch(data)
			hosts := themeCustomizeHosts(t, renderThemeGlobalBlockPage(t, data))

			for _, slot := range []string{"headerTemplateId", "footerTemplateId", "announcementTemplateId", "popupTemplateId"} {
				body, ok := hosts[slot]
				if !ok {
					t.Fatalf("槽位 %s 缺少自定义入口", slot)
				}
				if pair, linked := tc.linked[slot]; linked {
					wantHref := `/workbench?template=` + pair[0] + `&amp;entityType=` + pair[1]
					wantHrefRaw := `/workbench?template=` + pair[0] + `&entityType=` + pair[1]
					if !strings.Contains(body, wantHref) && !strings.Contains(body, wantHrefRaw) {
						t.Fatalf("槽位 %s 有候选内选中项，入口应指向 %q: %s", slot, pair[0], body)
					}
					continue
				}
				if strings.Contains(body, "href=") || strings.Contains(body, "data-block-customize-link") {
					t.Fatalf("槽位 %s 没有候选内选中项，入口不该有链接: %s", slot, body)
				}
				if !strings.Contains(body, "<button") || !strings.Contains(body, "disabled") {
					t.Fatalf("槽位 %s 没有候选内选中项，入口应是 disabled 的 button: %s", slot, body)
				}
				if !strings.Contains(body, `aria-disabled="true"`) || !strings.Contains(body, `type="button"`) {
					t.Fatalf("槽位 %s 的不可点击入口缺 aria-disabled / type=button: %s", slot, body)
				}
			}
		})
	}
}

// 页面脚本的同步逻辑：沿用本仓已有的 node --eval + 最小 DOM 桩做法
// （ui_assets_test.go / select_contract_test.go），执行的是页面 <script> 原文。
func TestThemeGlobalBlockCustomizeScriptSyncsHref(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("自定义入口脚本检查要求 Node")
		}
		t.Skip("缺少 Node")
	}

	data := themeGlobalBlockPageData(t)
	data["HeaderTemplateOptions"] = []map[string]any{
		{"ID": "tpl-h", "Name": "站点页眉", "SuffixKey": "", "SuffixFallback": "", "Selected": true},
	}

	out := renderThemeGlobalBlockPage(t, data)
	script := themePageScript(t, out)
	if strings.TrimSpace(script) == "" {
		t.Fatal("主题设置页没有 script（回填与自定义入口同步已丢失）")
	}

	cmd := exec.Command(node, "--eval", themeCustomizeProbe)
	cmd.Env = append(os.Environ(), "THEME_PAGE_SCRIPT="+script)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("自定义入口同步契约失败: %v\n%s", err, o)
	}
}

func themePageScript(t *testing.T, out string) string {
	t.Helper()
	// 页面脚本已迁为模块资产：按渲染出的 script src 读取内嵌 JS；兼容旧内联形态。
	// 页面还从 layout 继承了同步的 theme-boot.js，这里只取主题设置页自己的脚本（theme-settings.js）。
	const marker = `<script src="/static/js/ui/theme-settings.js`
	if i := strings.Index(out, marker); i >= 0 {
		rest := out[i+len(`<script src="/static/js/ui/`):]
		if j := strings.Index(rest, `"`); j > 0 {
			name := strings.SplitN(rest[:j], "?", 2)[0]
			data, err := AssetFile("js/ui/" + name)
			if err == nil {
				return string(data)
			}
			t.Fatalf("读取页面脚本资产失败: %v", err)
		}
	}
	const open = "<script>"
	i := strings.LastIndex(out, open)
	if i < 0 {
		return ""
	}
	rest := out[i+len(open):]
	j := strings.Index(rest, "</script>")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func keysOfStringMap(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// 探针脚本：最小 DOM 桩执行页面脚本。
const themeCustomizeProbe = `
const fs = require('node:fs'), vm = require('node:vm'), assert = require('node:assert/strict');
const pageScript = process.env.THEME_PAGE_SCRIPT || '';

class El {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.attrs = {};
    this.children = [];
    this.textContent = '';
    this._value = '';
    this.listeners = {};
  }
  get className() { return this.attrs['class'] || ''; }
  set className(v) { this.attrs['class'] = v; }
  // option 的 value 就是 value 属性（页面脚本靠它比对候选）；select 等仍走 _value。
  get value() { return this.tagName === 'OPTION' ? (this.attrs['value'] || '') : this._value; }
  set value(v) { this._value = String(v); this.attrs['value'] = String(v); }
  get options() { return this.children.filter(c => c.tagName === 'OPTION'); }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); }
  appendChild(n) { this.children.push(n); return n; }
  set innerHTML(v) { if (v === '') this.children = []; }
  addEventListener(type, fn) { (this.listeners[type] || (this.listeners[type] = [])).push(fn); }
  fire(type) { (this.listeners[type] || []).slice().forEach(fn => fn.call(this, {type, target: this})); }
  all() { const out = []; const walk = n => n.children.forEach(c => { out.push(c); walk(c); }); walk(this); return out; }
  querySelector(sel) { return this.all().find(n => matches(n, sel)) || null; }
  querySelectorAll(sel) { return this.all().filter(n => matches(n, sel)); }
}

// 复合选择器：纯 tag / 纯 [attr] / tag[attr=value]。页面脚本只用这三类。
function matchesCompound(node, one) {
  if (one.startsWith('[') && one.endsWith(']')) {
    const body = one.slice(1, -1), eq = body.indexOf('=');
    if (eq < 0) return node.hasAttribute(body);
    let val = body.slice(eq + 1);
    if (val.length > 1 && (val[0] === val[val.length - 1]) && (val[0] === '"' || val[0] === "'")) val = val.slice(1, -1);
    return node.getAttribute(body.slice(0, eq)) === val;
  }
  if (/^[a-zA-Z]+$/.test(one)) return node.tagName === one.toUpperCase();
  const m = /^([a-zA-Z]+)\[([^\]=]+)=(["']?)(.*)\3\]$/.exec(one);
  if (m) return node.tagName === m[1].toUpperCase() && node.getAttribute(m[2]) === m[4];
  throw new Error('探针 DOM 桩不支持的选择器: ' + one);
}

function matches(node, sel) {
  return String(sel).split(',').map(s => s.trim()).filter(Boolean).some(one => matchesCompound(node, one));
}

// select 自带服务端渲染好的选项与选中态；入口是服务端那一版（链接或空态 button）。
function buildPage(slots) {
  const root = new El('div'), form = new El('form');
  form.attrs['id'] = 'theme-settings-form';
  form.attrs['data-project-id'] = 'p1';
  const json = new El('script');
  json.attrs['id'] = 'theme-settings-json';
  json.textContent = JSON.stringify({headerTemplateId: 'tpl-h', footerTemplateId: '', announcementTemplateId: ''});
  root.appendChild(json); root.appendChild(form);
  slots.forEach(slot => {
    const select = new El('select');
    select.attrs['name'] = slot.name;
    select.value = slot.selected;
    slot.ids.forEach(id => { const o = new El('option'); o.setAttribute('value', id); select.appendChild(o); });
    form.appendChild(select);

    const wrap = new El('div');
    wrap.attrs['class'] = 'form-inline';
    wrap.attrs['data-block-customize'] = slot.name;
    wrap.attrs['data-entity-type'] = slot.entityType;
    wrap.attrs['data-customize-empty-title'] = '先选一个模板再自定义';
    const node = new El(slot.serverLink ? 'a' : 'button');
    node.attrs['class'] = 'btn btn-sm btn-secondary';
    node.textContent = '自定义';
    if (slot.serverLink) {
      node.attrs['data-block-customize-link'] = '';
      node.attrs['href'] = slot.serverLink;
    } else {
      node.attrs['type'] = 'button';
      node.attrs['data-block-customize-empty'] = '';
      node.attrs['disabled'] = '';
      node.attrs['aria-disabled'] = 'true';
    }
    wrap.appendChild(node);
    form.appendChild(wrap);
  });
  return {root, form};
}

const page = buildPage([
  {name: 'headerTemplateId', entityType: 'header', ids: ['', 'tpl-h', 'tpl/f x&y'], selected: 'tpl-h', serverLink: '/workbench?template=tpl-h&entityType=header&projectId=p1'},
  {name: 'footerTemplateId', entityType: 'footer', ids: ['', 'tpl-f'], selected: '', serverLink: ''},
  {name: 'announcementTemplateId', entityType: 'announcement', ids: ['', 'tpl-a'], selected: '', serverLink: ''},
]);
const document = {
  getElementById: id => page.root.all().find(n => n.getAttribute('id') === id) || null,
  createElement: tag => new El(tag),
};
const ctx = {document, window: {}, console, encodeURIComponent, JSON, String, Object, Array};

vm.runInNewContext(pageScript, ctx);
assert.equal(page.form.getAttribute('data-theme-settings-ready'), '1', '初始化标记没有落到表单上');

const entry = name => {
  const host = page.form.querySelector('[data-block-customize="' + name + '"]');
  return host.querySelector('[data-block-customize-link]') || host.querySelector('[data-block-customize-empty]');
};
const selectOf = name => page.form.querySelectorAll('select[name="' + name + '"]')[0];

// 1) 初始化后：服务端 selected=tpl-h，入口是可点击链接，指向选中模板
let header = entry('headerTemplateId');
assert.equal(header.tagName, 'A', '有选择时入口应是 a');
assert.equal(header.getAttribute('href'), '/workbench?template=tpl-h&entityType=header&projectId=p1', '初始化后 href 没指向选中模板');
assert.equal(header.hasAttribute('disabled'), false, '有选择时入口不该带 disabled');
assert.equal(header.textContent, '自定义', '入口文案应在改写时保留');

// 2) 空选择：button + disabled + 无 href
['footerTemplateId', 'announcementTemplateId'].forEach(name => {
  const e = entry(name);
  assert.equal(e.tagName, 'BUTTON', name + ' 空选择时入口应是 button');
  assert.equal(e.hasAttribute('disabled'), true, name + ' 空选择时入口应 disabled');
  assert.equal(e.getAttribute('href'), null, name + ' 空选择时入口不该有 href');
});

// 3) 换选新值：href 跟着变，id 走 encodeURIComponent
const headerSelect = selectOf('headerTemplateId');
headerSelect.value = 'tpl/f x&y';
headerSelect.fire('change');
header = entry('headerTemplateId');
assert.equal(header.getAttribute('href'), '/workbench?template=' + encodeURIComponent('tpl/f x&y') + '&entityType=header&projectId=p1',
  '换选后 href 没有跟着变 / 没有编码 id');

// 4) 选到候选之外：不给链接
headerSelect.value = 'tpl-not-in-list';
headerSelect.fire('change');
header = entry('headerTemplateId');
assert.equal(header.tagName, 'BUTTON', '候选外的值不该渲染成链接');
assert.equal(header.getAttribute('type'), 'button', '候选外的值生成的 button 也必须 type=button');
assert.equal(header.getAttribute('href'), null, '候选外的值不该给出 href');

// 5) 清空：变回不可点击，且必须是 type=button
headerSelect.value = '';
headerSelect.fire('change');
header = entry('headerTemplateId');
assert.equal(header.tagName, 'BUTTON', '清空选择后入口应变回 button');
assert.equal(header.getAttribute('type'), 'button', '脚本生成的 button 必须显式 type=button');
assert.equal(header.hasAttribute('disabled'), true, '清空选择后入口应 disabled');
assert.equal(header.getAttribute('href'), null, '清空选择后入口不该保留 href');
assert.equal(header.getAttribute('data-block-customize-link'), null, '清空选择后不该还挂着链接标记');

// 6) 三个槽位各自独立
const annSelect = selectOf('announcementTemplateId');
annSelect.value = 'tpl-a';
annSelect.fire('change');
assert.equal(entry('announcementTemplateId').getAttribute('href'), '/workbench?template=tpl-a&entityType=announcement&projectId=p1', '公告条入口没跟着选中值走');
assert.equal(entry('footerTemplateId').hasAttribute('disabled'), true, '公告条换选不该影响页脚槽位');

// 7) 重复执行：同步逻辑不翻倍、状态不漂移
vm.runInNewContext(pageScript, ctx);
annSelect.value = '';
annSelect.fire('change');
assert.equal(entry('announcementTemplateId').hasAttribute('disabled'), true, '重复执行后同步逻辑异常');
console.log('ok');
`
