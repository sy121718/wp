package workbenchhttp

import (
	"context"
	"github.com/evanw/esbuild/pkg/api"
	"go_wp/internal/templates"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEditorBridgeQuickBarUsesRealHeight(t *testing.T) {
	raw, err := os.ReadFile("../../../../../pkg/builder/editor/src/js/editor/geometry-canvas.ts")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{"bar.offsetWidth", "bar.offsetHeight", "chromePlacement", "placement.y +", "wbGeometryToolbar", "编辑组件内容", `new MouseEvent("dblclick"`} {
		if !strings.Contains(src, want) {
			t.Fatalf("唯一几何工具条缺少 %q", want)
		}
	}
	if strings.Contains(editorBridgeAuthorSource(t), ".wb-quick-bar") {
		t.Fatal("旧工具条仍在桥接中")
	}
}

func TestEditorBridgeQuickBarDoesNotCoverSmallElement(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Skip("没有 Chromium")
	}
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(assets)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(geometryToolbarHarness))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	out, err := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox", "--window-size=1200,700", "--virtual-time-budget=8000", "--dump-dom", server.URL).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "TOOLBAR-PASS") {
		t.Fatalf("工具条真实尺寸验证失败：%s", out)
	}
}

const geometryToolbarHarness = `<!doctype html><html><head><style>
html,body{margin:0;font:14px system-ui}#shell{width:800px;height:450px;margin:90px 30px 0}iframe{border:0;width:100%;height:100%}
</style></head><body><div id="shell"><iframe id="frame"></iframe></div><pre id="out"></pre>
<script type="module">
import {installGeometry,refreshGeometry} from '/static/js/editor/geometry-canvas.js';
const frame=document.getElementById('frame');
frame.srcdoc='<style>html,body{margin:0}#tiny-top{position:absolute;left:0;top:0;width:20px;height:20px}#tiny-bottom{position:absolute;left:0;bottom:0;width:20px;height:20px}#tiny-narrow{position:absolute;right:0;top:200px;width:6px;height:20px}#tiny-full{position:absolute;inset:0}</style>'+['tiny-top','tiny-bottom','tiny-narrow','tiny-full'].map(id=>'<div id="'+id+'" data-sky-id="'+id+'"></div>').join('');
await new Promise(resolve=>frame.onload=resolve);
const nodes=['tiny-top','tiny-bottom','tiny-narrow','tiny-full'].map(id=>({id,type:'core.icon',props:{}}));
const self={doc:{settings:{layout:{mode:'full'}},root:nodes},undoStack:[],redoStack:[],device:'desktop',selectedId:'',findNode(id){return nodes.find(n=>n.id===id)},findParent(){return null}};
try {
 installGeometry(self,frame); const rows=[];
 for(const n of nodes){self.selectedId=n.id;refreshGeometry(self);const f=frame.getBoundingClientRect(),el=frame.contentDocument.getElementById(n.id).getBoundingClientRect(),bar=document.querySelector('[data-wb-geometry-toolbar]'),b=bar.getBoundingClientRect();
 const target={left:f.left+el.left,right:f.left+el.right,top:f.top+el.top,bottom:f.top+el.bottom};
 const overlap=Math.min(target.right,b.right)>Math.max(target.left,b.left)&&Math.min(target.bottom,b.bottom)>Math.max(target.top,b.top);
 rows.push({id:n.id,target,bar:b.toJSON(),overlap,placement:bar.dataset.placement});
 if(overlap)throw Error(JSON.stringify(rows));
 if(b.left<0||b.top<0||b.right>innerWidth||b.bottom>innerHeight)throw Error('越界'+JSON.stringify(rows));
 if(n.id==='tiny-full'){if(bar.dataset.placement!=='safe')throw Error('未走安全带');const stable=JSON.stringify({margin:frame.parentElement.style.marginTop,b:b.toJSON()});for(let i=0;i<30;i++){await new Promise(requestAnimationFrame);refreshGeometry(self);const next=document.querySelector('[data-wb-geometry-toolbar]').getBoundingClientRect();if(JSON.stringify({margin:frame.parentElement.style.marginTop,b:next.toJSON()})!==stable)throw Error('停靠振荡');}} 
 }
 let first;for(let i=0;i<5;i++){self.selectedId='tiny-full';refreshGeometry(self);const f=frame.getBoundingClientRect(),b=document.querySelector('[data-wb-geometry-toolbar]').getBoundingClientRect(),p={x:f.x,y:f.y,dx:b.x-f.x,dy:b.y-f.y};if(first&&JSON.stringify(first)!==JSON.stringify(p))throw Error('累积偏移');first=p;self.selectedId='';refreshGeometry(self);if(document.getElementById('shell').style.marginTop)throw Error('遗留安全带');}
 if(frame.clientWidth!==800||frame.contentWindow.innerWidth!==800||frame.clientHeight!==450)throw Error('改变iframe尺寸');
 if(frame.contentDocument.elementFromPoint(0,0)?.closest('[data-wb-ruler]'))throw Error('原点被标尺覆盖');
 document.getElementById('out').textContent='TOOLBAR-PASS '+JSON.stringify(rows);
}catch(e){document.getElementById('out').textContent='ERR:'+e.stack;}
</script></body></html>`

func TestEditorGeometryToolbarYieldsToOverlayInspector(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Skip("没有 Chromium")
	}
	root, err := filepath.Abs("../../../../../")
	if err != nil {
		t.Fatal(err)
	}
	// 测试直接使用当前源码；不依赖或写入生成资产。
	built := api.Build(api.BuildOptions{EntryPoints: []string{filepath.Join(root, "pkg/builder/editor/src/js/editor/geometry-canvas.ts")}, Bundle: true, Write: false, Format: api.FormatESModule, Platform: api.PlatformBrowser, Target: api.ES2022})
	if len(built.Errors) > 0 || len(built.OutputFiles) != 1 {
		t.Fatalf("测试源码转译失败: %v", built.Errors)
	}
	css, err := os.ReadFile(filepath.Join(root, "pkg/builder/editor/assets/css/editor.css"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/geometry-source.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(built.OutputFiles[0].Contents)
	})
	mux.HandleFunc("/editor.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write(css)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(geometryInspectorOverlayHarness))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-e", geometryInspectorOverlayProbe, server.URL, chrome)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "INSPECTOR-TOOLBAR-PASS") {
		t.Fatalf("检查器工具条避让失败: %v", err)
	}
}

const geometryInspectorOverlayHarness = `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/editor.css"><style>
.wb-topbar{height:94px}.wb-rule-control{position:absolute;left:20px;width:250px;height:36px}#wb-inspector[hidden]{display:none!important}#wb-canvas{border:0;width:100%;height:100%}
</style></head><body class="wb-body"><header class="wb-topbar">独立工具条窄审</header><main class="wb-main" id="main"><aside class="wb-inspector" id="wb-inspector" hidden><div class="wb-sidebar-top">元素属性</div><button class="wb-rule-control">规则条件</button></aside><section class="wb-stage"><div class="wb-canvas-toolbar">页面</div><div class="wb-canvas-wrap"><div class="wb-canvas-frame" id="wb-canvas-frame"><iframe id="wb-canvas"></iframe></div></div></section></main><script type="module">
import {installGeometry,refreshGeometry} from '/geometry-source.js';
const frame=document.getElementById('wb-canvas');frame.srcdoc='<style>html,body{margin:0;height:100%}#selected{position:absolute;left:0;top:210px;width:90%;height:100px}</style><div id="selected" data-sky-id="selected"></div>';
await new Promise(resolve=>frame.onload=resolve);
const node={id:'selected',type:'core.form',props:{advanced:{}}};const self={doc:{settings:{layout:{mode:'full'}},root:[node]},undoStack:[],redoStack:[],device:'desktop',selectedId:'selected',_patchSeq:0,findNode(id){return id==='selected'?node:null},findParent(){return null},refreshCanvas(){},renderUI(){}};
window.probe={self,frame,clicks:0,refresh(){refreshGeometry(self)}};document.querySelector(".wb-rule-control").addEventListener("click",()=>window.probe.clicks++);installGeometry(self,frame);window.probe.bar=document.querySelector("[data-wb-geometry-toolbar]");window.probe.ready=true;
</script></body></html>`

const geometryInspectorOverlayProbe = `
const assert=require('node:assert/strict');const puppeteer=require('/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async()=>{const browser=await puppeteer.launch({executablePath:process.argv[2],headless:true,args:['--no-sandbox','--disable-gpu']});try{const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
for(const width of [375,768,1440]){await page.setViewport({width,height:1000});await page.goto(process.argv[1],{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.probe?.ready);
const measure=()=>page.evaluate(()=>{const p=window.probe,f=p.frame.getBoundingClientRect(),panel=document.querySelector('#wb-inspector'),a=panel.getBoundingClientRect(),bar=document.querySelector('[data-wb-geometry-toolbar]'),b=bar.getBoundingClientRect(),rule=document.querySelector('.wb-rule-control'),r=rule.getBoundingClientRect(),hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return {frame:f.toJSON(),iframe:[p.frame.clientWidth,p.frame.clientHeight,p.frame.contentWindow.innerWidth,p.frame.contentWindow.innerHeight],panel:a.toJSON(),bar:b.toJSON(),display:getComputedStyle(bar).display,intersection:Math.max(0,Math.min(a.right,b.right)-Math.max(a.left,b.left))*Math.max(0,Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)),rule:r.toJSON(),hit:hit?.outerHTML.slice(0,160),ruleHit:hit===rule,sameBar:bar===p.bar,clicks:p.clicks,count:document.querySelectorAll('[data-wb-geometry-toolbar]').length,doc:JSON.stringify(p.self.doc),undo:p.self.undoStack.length,style:p.frame.contentDocument.getElementById('selected').getAttribute('style')}});
const before=await measure();await page.evaluate(()=>{const bar=document.querySelector('[data-wb-geometry-toolbar]').getBoundingClientRect(),main=document.querySelector('#main').getBoundingClientRect();document.querySelector('.wb-rule-control').style.top=(bar.top-main.top+4)+'px';document.querySelector('#wb-inspector').hidden=false;document.querySelector('#main').classList.add('is-panel-open');window.probe.refresh();});
await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));const opened=await measure();console.log('INSPECTOR-RECT '+width+' '+JSON.stringify({before,opened}));
if(width===375){assert.equal(opened.display,'none');assert.equal(opened.ruleHit,true);assert.deepEqual(opened.iframe,before.iframe);assert.equal(await page.evaluate(()=>getComputedStyle(window.probe.frame.contentDocument.querySelector('[data-wb-geometry]')).display),'none');}else assert.equal(opened.intersection,0);
if(width===768){await page.evaluate(()=>{const panel=document.querySelector('#wb-inspector');panel.style.cssText='position:absolute;width:120px;left:0;top:0;bottom:0';document.querySelector('.wb-rule-control').style.width='80px';window.probe.refresh()});await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));const partial=await measure();console.log('INSPECTOR-PARTIAL '+JSON.stringify(partial));assert.equal(partial.display,'flex');assert.equal(partial.intersection,0);assert.equal(partial.sameBar,true);assert.equal(partial.ruleHit,true);await page.evaluate(()=>{document.querySelector('#wb-inspector').removeAttribute('style');document.querySelector('.wb-rule-control').style.width='';window.probe.refresh()});}
assert.equal(opened.count,1);assert.equal(opened.sameBar,true);await page.click('.wb-rule-control');assert.equal((await measure()).clicks,1);
await page.evaluate(()=>{document.querySelector('#wb-inspector').hidden=true;document.querySelector('#main').classList.remove('is-panel-open')});await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display!=='none');const closed=await measure();assert.equal(closed.count,1);assert.equal(closed.sameBar,true);assert.deepEqual(closed.iframe,before.iframe);assert.equal(closed.doc,before.doc);assert.equal(closed.undo,0);
// 面板在真实 pointer 手势中打开必须恢复预览并释放本手势。
const b=await page.$eval('[data-wb-geometry-move]',e=>{const r=e.getBoundingClientRect();return{x:r.x+r.width/2,y:r.y+r.height/2}});await page.mouse.move(b.x,b.y);await page.mouse.down();await page.mouse.move(b.x+14,b.y+8,{steps:4});const moving=await measure();assert.notEqual(moving.style,closed.style);
await page.evaluate(()=>{document.querySelector('#wb-inspector').hidden=false;document.querySelector('#main').classList.add('is-panel-open')});await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display==='none'||innerWidth>760);if(width===375){const cancelled=await measure();assert.equal(cancelled.style,closed.style);assert.equal(cancelled.doc,before.doc);assert.equal(cancelled.undo,0);await page.setViewport({width:768,height:1000});await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display!=='none');assert.equal((await measure()).sameBar,true);await page.setViewport({width:375,height:1000});await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display==='none');assert.equal((await measure()).ruleHit,true);await page.evaluate(()=>{const panel=document.querySelector('#wb-inspector');panel.style.height='80px';panel.style.bottom='auto'});await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display!=='none');assert.equal((await measure()).sameBar,true);await page.evaluate(()=>document.querySelector('#wb-inspector').removeAttribute('style'));await page.waitForFunction(()=>getComputedStyle(document.querySelector('[data-wb-geometry-toolbar]')).display==='none');}
await page.keyboard.press('Escape');await page.mouse.up();await page.evaluate(()=>{document.querySelector('#wb-inspector').hidden=true;document.querySelector('#main').classList.remove('is-panel-open');window.probe.refresh()});assert.equal((await measure()).count,1);
}assert.deepEqual(errors,[]);console.log('INSPECTOR-TOOLBAR-PASS');}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1});
`
