//go:build uitest

package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestLayoutControls 用相同内容对照窄列、正常留白和媒体失效，避免只检查页面是否溢出。
func TestLayoutControls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><style>
		body{margin:0;color:#111;background:white;font:16px/24px sans-serif}
		main{padding:32px} section{display:grid;gap:16px} article{background:#f3f4f6;min-height:80px}
		img{width:100%;height:100px;display:block}
		</style><main><h1>商品中心</h1><section><article>短袖<br>¥12.34<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='100' height='80'/%3E"></article>
		<aside hidden>排行</aside><article>外套<br>¥23.45<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='100' height='80'/%3E"></article></section></main>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, err := Open(ctx, Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		name, css              string
		width                  int64
		columns                int
		media, problem, advice string
	}{
		{"窄屏单列缩成内容宽度", "section{width:156px}", 375, 1, "", "占宽不足", ""},
		{"单侧留白复核", "section{width:156px}", 375, 0, "", "", "单侧留白"},
		{"居中窄栏", "section{width:156px;margin:auto}", 375, 0, "", "", ""},
		{"行距异常", "section{gap:200px}", 375, 0, "", "", "行间空档"},
		{"中间有内容", "aside{display:block;height:200px}", 375, 0, "", "", ""},
		{"隐藏面板", "section{display:none}", 375, 0, "", "", ""},
		{"正常单列", "", 375, 1, "", "", ""},
		{"正常双列", "section{grid-template-columns:1fr 1fr}", 768, 2, "", "", ""},
		{"末行未满", "section{grid-template-columns:repeat(3,1fr)}", 1440, 3, "", "", ""},
		{"错误换行", "", 768, 2, "", "预期 2 列", ""},
		{"第二张主图缺失", "article:last-child img{display:none}", 375, 1, "img", "article[1] 必需图片", ""},
		{"未配置主图", "", 375, 1, "img.cover", "必需图片", ""},
		{"目标列表为空", "section{display:none}", 375, 1, "", "没有可测的列表项", ""},
		{"主图过窄", "img{width:30px}", 375, 1, "img", "主图不足", ""},
		{"全部主图正常", "", 375, 1, "img", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer s.CaptureFailure(t)
			if err := s.Do(chromedp.EmulateViewport(tc.width, 900)); err != nil {
				t.Fatal(err)
			}
			if err := s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			if _, err := Eval[bool](s, `(()=>{document.querySelector('style').textContent+=`+jsString(tc.css)+`;return true})()`); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`document.images.length===2 && Array.from(document.images).every(img=>img.naturalWidth>0)`, 2*time.Second); err != nil {
				t.Fatal(err)
			}
			r, err := s.InspectLayout("main", "article", tc.columns, tc.media)
			if err != nil {
				t.Fatal(err)
			}
			matches := func(got []string, want string) bool {
				return (len(got) == 0) == (want == "") && strings.Contains(strings.Join(got, ";"), want)
			}
			want := 2
			if tc.css == "section{display:none}" {
				want = 0
			}
			if !matches(r.Errors, tc.problem) || !matches(r.Advice, tc.advice) || r.Measured != want {
				t.Fatalf("预期错误 %q、建议 %q，报告 %+v", tc.problem, tc.advice, r)
			}
		})
	}
}

// TestVisualQualityControls 同结构的正常页面与变异页面要有不同结论，建议不能升级为业务失败。
func TestVisualQualityControls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/placeholder.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="140" height="140"/>`))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><style>
		body{margin:0;font:16px/24px sans-serif} main{padding:20px} section{display:grid;gap:12px}
		article{padding:16px;border-radius:8px;background:#eee}h2,p{margin:0}h2{font:700 20px/28px sans-serif}
		button{height:36px;font:inherit;font-size:14px;line-height:22px}button.primary{background:#135;color:white}
		img{width:100%;height:140px;object-fit:cover}</style><main><section>`))
		for range 3 {
			_, _ = w.Write([]byte(`<article><h2>商品标题</h2><p>棉质宽松上衣</p><img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='140' height='140'/%3E"><div><button class="primary">购买</button><button>收藏</button></div></article>`))
		}
		_, _ = w.Write([]byte(`</section></main>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	s, err := Open(ctx, Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Do(chromedp.EmulateViewport(375, 900)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, change, category, rule string }{
		{"正常页面", ``, "", ""},
		{"多段空白", `title.style.marginBottom='160px';img.style.marginTop='160px'`, "space", "sparse-block"},
		{"图片拉伸", `img.style.objectFit='fill'`, "balance", "image-stretch"},
		{"示例文案", `title.textContent='请输入标题'`, "content", "sample-copy"},
		{"主次样式相同", `first.querySelector('button:last-child').style.cssText='background:#135;color:white'`, "hierarchy", "flat-action"},
		{"同组圆角", `first.style.borderRadius='20px'`, "consistency", "peer-style"},
		{"同组字号", `first.style.fontSize='18px'`, "consistency", "peer-style"},
		{"空间利用率", `first.style.minHeight='850px'`, "space", "empty-card"},
		{"视觉层级", `title.style.font='inherit'`, "hierarchy", "flat-title"},
		{"主操作竞争", `first.querySelector('button:last-child').className='primary'`, "hierarchy", "primary-actions"},
		{"设计一致性", `first.style.padding='32px'`, "consistency", "peer-style"},
		{"按钮高度", `first.querySelector('button:last-child').className='primary'; first.querySelector('button:last-child').style.height='30px'`, "consistency", "peer-style"},
		{"不同角色允许不同样式", `first.className='featured'; first.style.padding='32px'`, "", ""},
		{"内容完整性", `title.textContent='{{ product.name }}'`, "content", "template-token"},
		{"正文代码示例", `title.innerHTML='<code>{{ product.name }}</code>'`, "", ""},
		{"空组件", `first.replaceChildren();first.style.height='80px'`, "content", "empty-block"},
		{"占位图片", `img.src='/placeholder.svg'`, "content", "placeholder"},
		{"图片损坏", `img.src='data:image/png;base64,AAAA'`, "content", "broken-image"},
		{"视觉平衡", `section.style.marginTop='490px'`, "balance", "late-start"},
		{"内容挤在角落", `section.style.width='135px';for (const image of document.images) image.style.display='none'; for(const a of section.children) a.style.padding='0'`, "balance", "corner"},
		{"隐藏组件不参与", `first.hidden=true;title.textContent='undefined'`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer s.CaptureFailure(t)
			if err := s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			if _, err := Eval[bool](s, `(()=>{const section=document.querySelector('section'),first=section.firstElementChild,title=first.querySelector('h2'),img=first.querySelector('img');`+tc.change+`;return true})()`); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`Array.from(document.images).every(img=>img.complete)`, 2*time.Second); err != nil {
				t.Fatal(err)
			}
			r, err := s.InspectQuality("main", "article", ".primary")
			if err != nil {
				t.Fatal(err)
			}
			if tc.rule == "" {
				if len(r.Findings) > 0 {
					t.Fatalf("正常样本误报：%+v", r)
				}
				for _, dim := range []string{"space", "hierarchy", "consistency", "content", "balance"} {
					if r.Coverage[dim] == 0 {
						t.Fatalf("漏测 %s：%+v", dim, r)
					}
				}
				return
			}
			for _, f := range r.Findings {
				if f.Category == tc.category && f.Rule == tc.rule && f.Target != "" && f.Detail != "" && r.Coverage[f.Category] > 0 {
					if (f.Level == "error") != (tc.rule == "broken-image") {
						t.Fatalf("错误分级：%+v", f)
					}
					return
				}
			}
			t.Fatalf("未识别 %s：%+v", tc.rule, r)
		})
	}
	t.Run("图标与底栏不是正文空白", func(t *testing.T) {
		if err := s.Navigate(server.URL); err != nil {
			t.Fatal(err)
		}
		r, err := Eval[QualityReport](s, `(() => {
			const main = document.querySelector('main');
			main.style.cssText = 'position:fixed;bottom:0';
			main.innerHTML = '<svg width="24" height="24"><circle cx="12" cy="12" r="10"/></svg>';
			return (`+inspectQuality+`)({root:'main',items:'svg'});
		})()`)
		if err != nil || len(r.Findings) != 0 || r.Coverage["space"] != 1 || r.Coverage["balance"] != 0 {
			t.Fatalf("固定图标误报：%+v %v", r, err)
		}
	})
	t.Run("内容区滚动后不再计入首屏", func(t *testing.T) {
		if err := s.Navigate(server.URL); err != nil {
			t.Fatal(err)
		}
		scrolled, err := Eval[bool](s, `(() => {
			const main = document.querySelector('main');
			main.style.cssText = 'height:300px;overflow:auto';
			main.scrollTop = 200;
			return main.scrollTop > 0 && scrollY === 0;
		})()`)
		if err != nil || !scrolled {
			t.Fatalf("未触发内容区滚动：%v", err)
		}
		r, err := s.InspectQuality("main", "article", ".primary")
		if err != nil || r.Coverage["balance"] != 0 || r.Coverage["space"] != 3 {
			t.Fatalf("续载后仍应测量卡片，但不能重复计算首屏：%+v %v", r, err)
		}
	})
	for _, tc := range []struct{ name, overflow string }{
		{"祖先裁剪必需金额", "hidden"}, {"局部可滚动金额", "auto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			// 字段自身有足够宽度；只有检查外层裁剪边界才能发现数字丢失。
			r, err := Eval[QualityReport](s, `(() => {
				const field = document.querySelector('article p');
				field.style.cssText = 'width:48px;overflow-x:`+tc.overflow+`';
				field.innerHTML = '<strong style="white-space:nowrap">¥ 9876543.21</strong>';
				return (`+inspectQuality+`)({root:'main',items:'article:first-child',required:['strong']});
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			if tc.overflow == "hidden" {
				if len(r.Findings) != 1 || r.Findings[0].Rule != "clipped-field" || r.Findings[0].Level != "error" {
					t.Fatalf("未识别祖先裁剪：%+v", r)
				}
			} else if len(r.Findings) != 0 {
				t.Fatalf("正常滚动被误报：%+v", r)
			}
		})
	}
	t.Run("必需字段缺失", func(t *testing.T) {
		if err := s.Navigate(server.URL); err != nil {
			t.Fatal(err)
		}
		// 业务契约由页面指定；同样的缺字段，在明确要求标题时才阻断。
		if _, err := Eval[bool](s, `(()=>{document.querySelector('article h2').remove();return true})()`); err != nil {
			t.Fatal(err)
		}
		r, err := Eval[QualityReport](s, `(`+inspectQuality+`)({root:'main',items:'article',required:['h2']})`)
		if err != nil || len(r.Findings) != 1 || r.Findings[0].Rule != "required-field" || r.Findings[0].Level != "error" {
			t.Fatalf("必需标题未被拦截：%+v %v", r, err)
		}
	})
}
