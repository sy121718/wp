package productgallery

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

func renderGallery(t *testing.T, mode string) string {
	t.Helper()
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"product_gallery.html": {Data: []byte(galleryTemplate)}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("product_gallery.html")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	ctx := &core.RenderContext{CSS: core.NewCSSBuckets(), HeroImageClaimed: new(bool), Content: stubContent{"product.id": "42", "product.defaultImage": "/storage/42.png", "product.images": `["/storage/42.jpg","/storage/other.jpg"]`}, AssetBatchProbe: func(urls []string) (map[string]core.ImageCandidates, error) {
		calls++
		return map[string]core.ImageCandidates{
			"/storage/42.png": {SourceWebP: "/storage/transparent.webp", Width: 600, Height: 600},
			"/storage/42.jpg": {Srcset: "/storage/thumb.jpg 320w, /storage/full.jpg 768w", Width: 1200, Height: 1200},
		}, nil
	}}
	view, err := nodeViewOf(&core.Node{ID: "gallery", Type: Type, Props: []byte(`{"dataMode":"current","thumbPos":"` + mode + `","enableZoom":true,"enableLightbox":true}`)}, false, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !*ctx.HeroImageClaimed {
		t.Fatalf("批量探测 %d 次，提名 %v", calls, *ctx.HeroImageClaimed)
	}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	if err := tpl.Execute(&buf, vars, view); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestProductGalleryResponsive(t *testing.T) {
	for _, mode := range []string{ThumbLeft, ThumbBottom, ThumbCombined, ThumbGrid2} {
		doc := renderGallery(t, mode)
		if !strings.Contains(doc, `type="image/webp" srcset="/storage/transparent.webp"`) || !strings.Contains(doc, `src="/storage/42.png"`) || strings.Contains(doc, `data-pg-lb-img src=`) || strings.Count(doc, `fetchpriority="high"`) != 1 || !strings.Contains(doc, "/storage/thumb.jpg 320w") {
			t.Errorf("%s: %s", mode, doc)
		}
	}
}

func TestProductGalleryResponsiveBrowser(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		t.Skip("缺少 Chrome")
	}
	var css core.CSSBuckets
	CompileCSS("gallery", &Props{ThumbPos: ThumbBottom}, &css)
	body := renderGallery(t, ThumbBottom)
	const driver = `window.addEventListener('load',async()=>{
const main=document.querySelector('[data-pg-main]'), thumbs=document.querySelectorAll('[data-pg-thumb]'),lb=document.querySelector('[data-pg-lb-img]'), stage=document.querySelector('.sky-pg-stage');
const check=(ok,msg)=>{if(!ok)throw Error(msg)};
const wait=()=>new Promise(r=>setTimeout(r,100));
const variant=(image)=>document.dispatchEvent(new CustomEvent('sky:variant-change',{detail:{image,productId:'42'}}));
try{
await wait();
check(main.currentSrc.endsWith('transparent.webp'),'主图');
check(thumbs[0].querySelector('img').currentSrc.endsWith('transparent.webp'),'透明缩略图');
check(thumbs[1].querySelector('img').currentSrc.endsWith('thumb.jpg'),'小尺寸缩略图');
check(main.clientWidth===stage.clientWidth && main.clientHeight===stage.clientHeight && stage.clientWidth===314,'缩放区域大小');
check(!performance.getEntriesByType('resource').some(r=>/42\.(png|jpg)$/.test(r.name)),'首屏提前加载原图');
thumbs[1].click();await wait();check(main.currentSrc.endsWith('full.jpg'),'切换 JPEG');
variant('/storage/42.png');await wait();check(main.currentSrc.endsWith('transparent.webp'),'切回透明图');
variant('/storage/other.jpg');await wait();check(main.currentSrc.endsWith('other.jpg'),'无候选回退');
thumbs[0].click();await wait();check(main.currentSrc.endsWith('transparent.webp'),'缩略图切回');
check(!performance.getEntriesByType('resource').some(r=>/42\.(png|jpg)$/.test(r.name)),'切换提前加载原图');
document.querySelector('[data-pg-open]').click();await wait();check(lb.currentSrc.endsWith('42.png'),'灯箱');
document.querySelector('[data-pg-close]').click();
stage.dispatchEvent(new MouseEvent('mousemove'));await wait();check(main.currentSrc.endsWith('42.png')&&stage.classList.contains('is-zoomed'),'悬停缩放');
thumbs[1].click();await wait();check(main.currentSrc.endsWith('full.jpg'),'放大后切换');
document.body.textContent='通过';
}catch(e){document.body.textContent=e.message}
})`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "public,max-age=600")
			if _, err := w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="600" height="600"></svg>`)); err != nil {
				t.Error(err)
			}
			return
		}
		w.Header().Set("Content-Type", "text/html;charset=utf-8")
		if _, err := w.Write([]byte(`<!doctype html><style>body{width:316px}*{box-sizing:border-box}` + css.String() + `</style><body>` + body + `<script>` + enhanceJS + `;initProductGalleries();` + driver + `</script>`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	out, err := exec.CommandContext(t.Context(), chrome, "--headless=new", "--disable-gpu", "--user-data-dir="+t.TempDir(), "--window-size=1200,900", "--virtual-time-budget=5000", "--dump-dom", server.URL).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "<body>通过</body>") {
		t.Fatalf("切换失败 %v: %s", err, out)
	}
}
