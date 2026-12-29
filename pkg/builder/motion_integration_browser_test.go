//go:build uitest

package builder

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// 每次构建用相同的三项数据，覆盖同一份卡片模板重复使用的情形。
type motionItems struct{ contractCollections }

func (m motionItems) ResolveCollection(ctx context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	items, err := m.contractCollections.ResolveCollection(ctx, source, filter)
	if err != nil || len(items) == 0 {
		return items, err
	}
	for i := 2; i <= 3; i++ {
		item := maps.Clone(items[0])
		item["id"] = fmt.Sprintf("item-%d", i)
		items = append(items, item)
	}
	return items, nil
}

func motionSample(t *testing.T, typ string, parts []string) templateFieldFixture {
	t.Helper()
	f := browserFixture(t, typ)
	var p map[string]any
	if err := json.Unmarshal([]byte(f.props), &p); err != nil {
		t.Fatal(err)
	}
	switch typ {
	case "core.card":
		p["imageSrc"] = "https://example.test/a.jpg"
		p["badgeText"] = "推荐"
	case "core.button":
		p["icon"] = map[string]string{"source": "media", "url": "https://example.test/a.jpg"}
	case "core.collectionLoop":
		f.children = []string{`{"id":"c1","type":"core.text","props":{"text":"内容","advanced":{"interaction":{"animationTracks":[{"name":"rise","staggerMs":90,"preset":"stagger"}]}}},"bindings":{"text":{"field":"item.name"}}}`}
	}
	advanced, _ := p["advanced"].(map[string]any)
	if advanced == nil {
		advanced = map[string]any{}
	}
	tracks := []core.AnimationTrack{{Name: "shared", Preset: "pulse"}}
	for i, device := range []string{"desktop", "tablet", "mobile"} {
		tracks = append(tracks, core.AnimationTrack{Name: device, Device: device, Preset: "rotate", DurationMs: (i + 1) * 1000})
	}
	for _, part := range parts {
		track := core.AnimationTrack{Name: part, Target: part, Preset: "stagger"}
		if part == "item" {
			track.StaggerMs = 120
		}
		tracks = append(tracks, track)
	}
	advanced["interaction"] = core.InteractionProps{Entrance: "fade-in-up", EntranceDelay: 0.2, AnimationTracks: tracks}
	p["advanced"] = advanced
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	f.props = string(raw)
	return f
}

// 在禁用发布脚本和外部资源的页面中检查真实 CSS 合成。基线交互由 TestBuilderComponentBrowser 验收。
func TestMotionComponentMatrix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		_, _ = w.Write([]byte("<!doctype html><html></html>"))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Navigate(server.URL); err != nil {
		t.Fatal(err)
	}
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	for _, typ := range core.Types() {
		t.Run(typ, func(t *testing.T) {
			meta, _ := core.PaletteOf(typ)
			f := motionSample(t, typ, meta.MotionParts)
			for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
				render := fieldContractContext()
				if f.mutate != nil {
					f.mutate(render)
				}
				render.Collection = motionItems{}
				commerceport.SetProduct(render, motionItems{})
				cp := compileComponentSample(t, f, render, common, mode, server.URL+"/")
				doc := renderOrFatal(t, cp)
				if strings.Contains(doc, "skyPointerBound") {
					t.Fatal("时间轴不应引入指针增强")
				}
				if typ == "core.slot" || typ == "core.layoutSlot" {
					continue
				}
				// innerHTML 不执行脚本，按最终文档样式顺序直接检查各目标的计算值。
				if _, err := browser.Eval[bool](s, `(()=>{document.documentElement.innerHTML=`+jsq(doc)+`;return !!document.body})()`); err != nil {
					t.Fatal(err)
				}
				for _, v := range []struct {
					width    int64
					duration string
					reduce   bool
				}{{1280, "1s", false}, {1025, "1s", false}, {1024, "2s", false}, {768, "2s", false}, {767, "3s", false}, {375, "3s", false}, {375, "", true}} {
					pref := "no-preference"
					if v.reduce {
						pref = "reduce"
					}
					if err := s.Do(chromedp.EmulateViewport(v.width, 900), chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
						_, err := cdp.Call(ctx, target, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: pref}}})
						return err
					})); err != nil {
						t.Fatal(err)
					}
					problem, err := browser.Eval[string](s, fmt.Sprintf(`(()=>{
						const root=document.querySelector('.sky-c-n1');
						if(!root)return '缺少根节点';
						const hits=root.querySelector('template[data-search-hit]'),results=root.querySelector('[data-search-results]');
						if(hits && !results.children.length)results.append(hits.content.cloneNode(true));
						const names=el=>getComputedStyle(el).animationName.split(', ').filter(n=>n.startsWith('sky-track-'));
						const parts=new Set([...root.querySelectorAll('*')].filter(el=>el.closest('[class*="sky-c-"]')===root).flatMap(names));
						const css=getComputedStyle(root);
						const reduced=%t;
						if(root.matches('.sky-marquee')) {
							const copies=[...root.querySelectorAll('.sky-marquee-track')];
							if(copies.filter(c=>getComputedStyle(c).display!=='none').length!==(reduced?1:2))return '跑马灯副本数量不符';
							if(reduced&&(getComputedStyle(copies[0]).animationName!=='none'||css.overflowX!=='auto'))return '静态内容不能横向浏览';
						}
						if(root.matches('.sky-cardstack--content')) {
							const card=root.querySelector('.sky-cardstack-card');
							root.classList.add('is-unfolded');
							const faded=getComputedStyle(card).color.includes('rgba(');
							root.classList.remove('is-unfolded');
							if(faded)return '展开误用了装饰数字颜色';
						}
						const background=root.querySelector('.sky-ifc-card.is-bg');
						if(background && getComputedStyle(background).backgroundColor==='rgb(255, 255, 255)')return '缺图时白字与白底重叠';
						if(reduced)return parts.size||names(root).length?'减少动态时仍播放':'';
						if(names(root).length!==2||!css.animationName.includes('sky-fade-in-up')||css.animationDuration.split(', ').at(-1)!==%q||!css.animationDelay.startsWith('0.2s'))return '根节点 '+[css.animationName,css.animationDuration,css.animationDelay];
						if(parts.size!==%d)return '部件命中 '+parts.size+'/'+%d+' '+[...parts];
						const verify=(selector,expected)=>{
							const rows=[...root.querySelectorAll(selector)];
							const delays=rows.map(el=>getComputedStyle(el).animationDelay).join(',');
							if(rows.length && selector!=='.sky-c-c1'){
								const last=rows.at(-1), previous=last.style.getPropertyValue('--sky-item-index');
								last.style.setProperty('--sky-item-index','100');
								const capped=getComputedStyle(last).animationDelay;
								last.style.setProperty('--sky-item-index',previous);
								if(capped!=='1.5s')return '长列表等待上限 '+capped;
							}
							return delays===expected?'':selector+' 延迟 '+delays;
						};
						const inline=[...root.querySelectorAll('*')].find(el=>names(el).length&&getComputedStyle(el).display==='inline'&&!['IMG','svg'].includes(el.tagName));
						if(inline)return '行内元素不能应用变换 '+inline.className;
						switch(%q) {
						case 'core.collectionLoop':return verify('.sky-loop-item','0s,0.12s,0.24s')||verify('.sky-c-c1','0s,0.09s,0.18s');
						case 'core.articleList':return verify('.sky-article-list-card','0s,0.12s,0.24s');
						case 'core.productList':return verify('.sky-product-list-item','0s,0.12s,0.24s');
						}
						return '';
					})()`, v.reduce, v.duration, len(meta.MotionParts), len(meta.MotionParts), typ))
					if err != nil || problem != "" {
						t.Fatalf("%s %dpx: %s %v", mode, v.width, problem, err)
					}
				}
			}
		})
	}
}

// 通过发布页实际的数据客户端刷新，防止只有静态 li 携带交错序号。
func TestMotionProductRefresh(t *testing.T) {
	f := motionSample(t, "core.productList", []string{"item"})
	render := fieldContractContext()
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	cp := compileComponentSample(t, f, render, common, CompileModePublish, "/")
	doc := renderOrFatal(t, cp)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(doc))
		case "/api/site/product/catalog":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"data":{"items":[{"id":"prod1","name":"新品甲"},{"id":"prod2","name":"新品乙"},{"id":"prod3","name":"新品丙"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Navigate(server.URL); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := browser.Eval[bool](s, `(()=>{
			window.refreshed=false;
			window.WPSiteData.refresh(document.querySelector('[data-site-catalog]')).finally(()=>window.refreshed=true);
			return true;
		})()`); err != nil {
			t.Fatal(err, s.Issues())
		}
		if err := s.WaitFor("window.refreshed", 3*time.Second); err != nil {
			t.Fatal(err, s.Issues())
		}
		got, err := browser.Eval[string](s, `[...document.querySelectorAll('.sky-product-list-item')].map(el=>el.dataset.catalogId+':'+getComputedStyle(el).animationDelay).join(',')`)
		if err != nil || got != "prod1:0s,prod2:0.12s,prod3:0.24s" {
			t.Fatalf("目录刷新 %q %v %v", got, err, s.Issues())
		}
	}
}
