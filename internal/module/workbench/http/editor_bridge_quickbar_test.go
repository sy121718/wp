package workbenchhttp

import (
	"go_wp/internal/templates"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestEditorBridgeQuickBarUsesRealHeight(t *testing.T) {
	raw, err := os.ReadFile("../../../../pkg/builder/editor/src/js/editor/geometry-canvas.ts")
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

const geometryToolbarHarness = `<!doctype html><html><head><link rel="stylesheet" href="/static/css/canvas-chrome.css"><style>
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

func TestEditorGeometryMoveBadgeAndToolbar(t *testing.T) {
	raw, err := os.ReadFile("../../../../pkg/builder/editor/src/js/editor/geometry-canvas.ts")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, want := range []string{
		"wbGeometryMoveBadge",
		"labels.moving",
		"spacingPopover",
		`bar.style.display = "none"`,
		"chromePlacement",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("移动标志与工具条的契约缺少 %q", want)
		}
	}
}
