package editor_test

import (
	json "go_wp/pkg/jsonx"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

// fieldCase 是驱动脚本里一条字段契约断言的结果。
type fieldCase struct {
	Name string `json:"name"`
	Ok   bool   `json:"ok"`
	Msg  string `json:"msg"`
}

// TestFieldContractError 用真实执行验证检查器字段的前置校验：
// 非法组合必须报错阻止写入，合法值（含逗号外链与 # 锚点归一形态）必须放行。
func TestFieldContractError(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过字段契约行为验证")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位用例文件路径")
	}
	srcPath := filepath.Join(filepath.Dir(file), "src", "js", "editor", "methods", "controls", "base.ts")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("读取 base.ts 失败: %v", err)
	}
	out := api.Transform(string(src), api.TransformOptions{
		Loader: api.LoaderTS, Format: api.FormatCommonJS, Target: api.ES2017,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("base.ts 转译失败: %+v", out.Errors)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "base.cjs"), out.Code, 0o600); err != nil {
		t.Fatalf("写转译产物失败: %v", err)
	}
	// base.ts 的依赖只在本用例里被加载，不参与字段契约判定：写最小桩件，
	// 避免为了跑一个纯函数把整个编辑器运行时（含 DOM）搬进 node。
	stubs := map[string]string{
		"geometry-inspector.cjs": `module.exports={geometryField:()=>false,commitGeometryEdit:()=>{}};`,
		"core.cjs":               `module.exports={wbColorPicker:()=>document.createElement('div'),optionLabel:(v)=>String(v)};`,
		"media-field.cjs":        `module.exports={createMediaField:()=>{}};`,
		"i18n.cjs":               `module.exports={wbText:(_k,fb)=>fb,wbFormat:(tpl,args)=>String(tpl).replace(/\\{(\\w+)\\}/g,(m,k)=>Object.prototype.hasOwnProperty.call(args,k)?String(args[k]):m)};`,
	}
	for name, code := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600); err != nil {
			t.Fatalf("写桩件 %s 失败: %v", name, err)
		}
	}
	// esbuild 转译后相对 import 仍是 ../../geometry-inspector.js 等路径，
	// 驱动脚本用 Module._resolveFilename 把它们指到桩件。
	if err := os.WriteFile(filepath.Join(dir, "driver.cjs"), []byte(fieldContractDriver), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}
	raw, err := exec.Command(node, filepath.Join(dir, "driver.cjs")).Output()
	if err != nil {
		stderr := ""
		if ee, isExit := err.(*exec.ExitError); isExit {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node 执行字段契约失败: %v\n%s", err, stderr)
	}
	var cases []fieldCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("解析驱动输出失败: %v\n%s", err, raw)
	}
	if len(cases) < 6 {
		t.Fatalf("驱动应覆盖 6 条规则，实际 %d 条: %s", len(cases), raw)
	}
	for _, c := range cases {
		if !c.Ok {
			t.Errorf("%s: %s", c.Name, c.Msg)
		}
	}
}

const fieldContractDriver = `
const Module = require('module');
const path = require('path');
const origResolve = Module._resolveFilename;
Module._resolveFilename = function(request, parent, isMain, options) {
  const stubs = { '../../geometry-inspector.js': 'geometry-inspector.cjs',
    '../../core.js': 'core.cjs', './media-field.js': 'media-field.cjs', '../../i18n.js': 'i18n.cjs' };
  if (stubs[request]) return path.join(__dirname, stubs[request]);
  return origResolve.apply(this, arguments);
};
globalThis.document = { createElement: () => ({}) };
const m = require('./base.cjs');
const cases = [];
function check(name, got, wantErr) {
  const hasErr = !!got;
  cases.push({ name: name, ok: hasErr === wantErr,
    msg: hasErr === wantErr ? '' : 'got "' + got + '" wantErr=' + wantErr });
}
const button = (action) => ({ id:'b1', type:'core.button', props: { action: action } });
const image = { id:'i1', type:'core.image', props: {} };

check('按钮 internal 配外链被挡', m.fieldContractError(button('internal'), 'props.value', 'https://a.test'), true);
check('按钮 external 配外链放行', m.fieldContractError(button('external'), 'props.value', 'https://a.test'), false);
check('按钮 anchor 带 # 归一后放行', m.fieldContractError(button('anchor'), 'props.value', '#demo'), false);
const anchorNorm = m.fieldContract(button('anchor'), 'props.value', '#demo');
check('按钮 anchor #id 归一为裸 ID', anchorNorm.error === '' && anchorNorm.normalized === 'demo', true);
check('按钮 anchor 裸 ID 放行', m.fieldContractError(button('anchor'), 'props.value', 'demo'), false);
check('图片 URL 含逗号放行', m.fieldContractError(image, 'props.src.desktop', 'https://cdn.test/f_auto,w_800/x.jpg'), false);
check('图片 URL 脚本协议被挡', m.fieldContractError(image, 'props.src.desktop', 'javascript:alert(1)'), true);
check('三端媒体对象合法地址放行', m.fieldContractError(image, 'props.src', { desktop: 'http://127.0.0.1:8080/storage/155.png', tablet: '', mobile: '' }), false);
check('三端媒体对象含空格被挡', m.fieldContractError(image, 'props.src', { desktop: 'https://cdn.test/has space.png', tablet: '', mobile: '' }), true);
check('三端媒体对象脚本协议被挡', m.fieldContractError(image, 'props.src', { desktop: 'https://cdn.test/ok.png', mobile: 'javascript:alert(1)' }), true);
console.log(JSON.stringify(cases));
`

// TestWebPUploadAccepted 用真实执行验证媒体库上传入口接受 WebP。
// WebP 上传返回 500 是采集真图落地的阻断项；这里的判据是宿主唯一上传入口
// 不会在客户端先把它挡掉（服务端解码与变体由媒体库负责）。
func TestWebPUploadAccepted(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过 WebP 上传判据验证")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位用例文件路径")
	}
	// 从 pkg/builder/editor 上溯到仓库根，再定位到应用宿主的 media.ts。
	srcPath := filepath.Join(filepath.Dir(file), "..", "..", "..",
		"internal", "templates", "src", "js", "editor-app", "methods", "media.ts")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("读取 media.ts 失败: %v", err)
	}
	out := api.Transform(string(src), api.TransformOptions{
		Loader: api.LoaderTS, Format: api.FormatCommonJS, Target: api.ES2017,
	})
	if len(out.Errors) > 0 {
		t.Fatalf("media.ts 转译失败: %+v", out.Errors)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "media.cjs"), out.Code, 0o600); err != nil {
		t.Fatalf("写转译产物失败: %v", err)
	}
	driver := filepath.Join(dir, "driver.cjs")
	if err := os.WriteFile(driver, []byte(webpUploadDriver), 0o600); err != nil {
		t.Fatalf("写驱动脚本失败: %v", err)
	}
	raw, err := exec.Command(node, driver).Output()
	if err != nil {
		stderr := ""
		if ee, isExit := err.(*exec.ExitError); isExit {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node 执行 WebP 判据失败: %v\n%s", err, stderr)
	}
	var cases []fieldCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("解析驱动输出失败: %v\n%s", err, raw)
	}
	for _, c := range cases {
		if !c.Ok {
			t.Errorf("%s: %s", c.Name, c.Msg)
		}
	}
}

const webpUploadDriver = `
const Module = require('module');
const path = require('path');
const origResolve = Module._resolveFilename;
Module._resolveFilename = function(request) {
  if (request === '../../editor/core.js') return path.join(__dirname, 'core.cjs');
  if (request === '../../editor/media-url.js') return path.join(__dirname, 'media-url.cjs');
  return origResolve.apply(this, arguments);
};
require('fs').writeFileSync(path.join(__dirname, 'core.cjs'),
  'module.exports={meta:{mediaBaseUrl:""},csrfHeaders:()=>({})};');
require('fs').writeFileSync(path.join(__dirname, 'media-url.cjs'),
  'module.exports={normalizeMediaURL:(v)=>String(v||"")};');
const m = require('./media.cjs');
const cases = [];
function check(name, got, want) {
  cases.push({ name: name, ok: got === want, msg: got === want ? '' : 'got ' + got + ' want ' + want });
}
check('WebP 图片可上传', m.isUploadableImage({name:'banner.webp',type:'image/webp'}), true);
check('大写扩展名 WebP 可上传', m.isUploadableImage({name:'Banner.WEBP',type:''}), true);
check('PNG 仍可上传', m.isUploadableImage({name:'x.png',type:'image/png'}), true);
check('脚本文件被挡', m.isUploadableImage({name:'x.js',type:'text/javascript'}), false);
console.log(JSON.stringify(cases));
`
