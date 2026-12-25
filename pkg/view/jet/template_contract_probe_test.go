package jet

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	jet "go_wp/pkg/view/engine"
)

type jcInner struct{ N int }

type jcRow struct {
	ComparePrice *float64
	Name         string
	Opts         []string
	NilPtr       *jcInner
}

// jcRender 用页面数据根执行模板：这一组用例只探 isset 对数据根键与 struct 字段的语义，
// 不经过请求级取词通道；取词契约由下面的执行期变量用例守。
func jcRender(t *testing.T, set *jet.Set, name string, data map[string]any) (out string, err error) {
	t.Helper()
	tmpl, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	defer func() {
		if r := recover(); r != nil {
			out = buf.String()
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	if e := tmpl.Execute(&buf, nil, data); e != nil {
		return buf.String(), e
	}
	return buf.String(), nil
}

func jcBool(b bool) string {
	if b {
		return "T"
	}
	return "F"
}

type jcCell struct {
	name  string
	value any
	want  bool
}

// jcMatrixCells 覆盖 isset 在数据根键上的取值分类：只有 typed nil 与零值要区分，
// 非 nil 的空 map / 空 slice / 空字符串都算「存在」。
func jcMatrixCells() []jcCell {
	var (
		nilFloat *float64
		nilRow   *jcRow
		nilSlice []string
		nilMap   map[string]any
		nilFunc  func()
		nilChan  chan int
		zero     = 0.0
	)
	return []jcCell{
		{"裸 nil（键存在、值为 nil 接口）", nil, false},
		{"typed nil *float64", nilFloat, false},
		{"typed nil *struct", nilRow, false},
		{"指向 0 的指针 *float64(&0.0)", &zero, true},
		{"数字 int 0", 0, true},
		{"数字 float64 0.0", 0.0, true},
		{"布尔 false", false, true},
		{"空字符串", "", true},
		{"非 nil 空 map", map[string]any{}, true},
		{"nil map（var m map[string]any）", nilMap, false},
		{"非空 map", map[string]any{"k": 1}, true},
		{"非 nil 空 slice", []string{}, true},
		{"nil slice（var s []string）", nilSlice, false},
		{"struct 零值", jcRow{}, true},
		{"非 nil 函数值", func() {}, true},
		{"typed nil func", nilFunc, false},
		{"typed nil chan", nilChan, false},
	}
}

// 数据根是 map 且键可选：isset 必须按 .X 与 .["X"] 两种表达式形态给同一个结果。
func TestJetContractIssetMatrix(t *testing.T) {
	const tpl = `field=[{{if isset(.X)}}T{{else}}F{{end}}] index=[{{if isset(.["X"])}}T{{else}}F{{end}}]`
	set := memHTMLSet(t, map[string]string{"probe/matrix.html": tpl})

	for _, c := range jcMatrixCells() {
		t.Run(c.name, func(t *testing.T) {
			out, err := jcRender(t, set, "probe/matrix.html", map[string]any{"X": c.value})
			if err != nil {
				t.Fatalf("矩阵格渲染失败（isset 对任何非缺键输入都不该报错）: %v", err)
			}
			want := fmt.Sprintf("field=[%s] index=[%s]", jcBool(c.want), jcBool(c.want))
			if out != want {
				t.Fatalf("格 %q 实测 %s，期望 %s", c.name, out, want)
			}
			if got := !isNil(c.value); got != c.want {
				t.Fatalf("Go 侧 !isNil(%#v) = %v，期望 %v", c.value, got, c.want)
			}
		})
	}
}

const jcShapeTpl = "isset=[{{if isset(EXPR)}}T{{else}}F{{end}}]"

// struct 字段与 map 键在 isset 下的取值形状：行元素是 struct 时字段一定存在，
// 可选 map 键才需要先做存在性判断。
func TestJetContractGuardShapeMatrix(t *testing.T) {
	var zero = 0.0
	for _, tc := range []struct {
		name string
		expr string
		data map[string]any
		want bool
	}{
		{"struct 字段：nil 指针", `.Row.ComparePrice`, map[string]any{"Row": jcRow{}}, false},
		{"struct 字段：非 nil 指针（指向 0）", `.Row.ComparePrice`, map[string]any{"Row": jcRow{ComparePrice: &zero}}, true},
		{"struct 字段：空串", `.Row.Name`, map[string]any{"Row": jcRow{}}, true},
		{"struct 字段：nil slice", `.Row.Opts`, map[string]any{"Row": jcRow{}}, false},
		{"struct 字段：非 nil 空 slice", `.Row.Opts`, map[string]any{"Row": jcRow{Opts: []string{}}}, true},
		{"struct 字段：嵌套 nil 指针", `.Row.NilPtr`, map[string]any{"Row": jcRow{}}, false},
		{"map 键：存在且为空串", `.["K"]`, map[string]any{"K": ""}, true},
		{"map 键：存在且为 nil 指针", `.["K"]`, map[string]any{"K": (*float64)(nil)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.ReplaceAll(jcShapeTpl, "EXPR", tc.expr)
			set := memHTMLSet(t, map[string]string{"probe/shape.html": src})
			out, err := jcRender(t, set, "probe/shape.html", tc.data)
			if err != nil {
				t.Fatalf("渲染失败: %v", err)
			}
			want := fmt.Sprintf("isset=[%s]", jcBool(tc.want))
			if out != want {
				t.Fatalf("实测 %s，期望 %s", out, want)
			}
		})
	}
}

// 缺键的 isset 必须静默给 F：这是全部可选键守卫的前提。
func TestJetContractMissingKeyIsSilentFalse(t *testing.T) {
	set := memHTMLSet(t, map[string]string{
		"probe/missing.html": `issetField=[{{if isset(.Missing)}}T{{else}}F{{end}}] issetIndex=[{{if isset(.["Missing"])}}T{{else}}F{{end}}]`,
	})
	out, err := jcRender(t, set, "probe/missing.html", map[string]any{})
	if err != nil {
		t.Fatalf("缺键的 isset 必须静默给 F，实际报错: %v", err)
	}
	if out != "issetField=[F] issetIndex=[F]" {
		t.Fatalf("缺键 isset 期望两个形态全 F，实际 %q", out)
	}
}

// 请求级取词只能走执行期 VarMap，不能注册成进程级 Set 全局。
func TestJetContractTranslatorMustNotBeASetGlobal(t *testing.T) {
	set := memHTMLSet(t, map[string]string{"probe/x.html": "x"})
	injectGlobals(set)

	for _, name := range []string{"t", "tf", "tn", "tr", "currentLocale", "currentTranslator", "lang"} {
		if v, found := set.LookupGlobal(name); found {
			t.Fatalf("Set 级全局 %q 被注册（%T）—— 请求级状态不能走 Set.AddGlobal", name, v)
		}
	}
	for _, name := range []string{"money", "paginationProps", "siteDateTime"} {
		if _, found := set.LookupGlobal(name); !found {
			t.Fatalf("生产全局 %q 未注册 —— injectGlobals 没生效，本用例前半不成立", name)
		}
	}
}

// 每渲染一份的 VarMap 必须被 include 继承：模板里的 t 在任意 include 深度都可见。
func TestJetContractPerRenderVarsChannelReachesInclude(t *testing.T) {
	set := memHTMLSet(t, map[string]string{
		"probe/parent.html": `P[{{include "child.html"}}]`,
		"probe/child.html":  `{{t("k", "兜底")}}`,
	})
	injectGlobals(set)

	tmpl, err := set.GetTemplate("probe/parent.html")
	if err != nil {
		t.Fatalf("取父模板失败: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(key, fallback string) string { return "L:" + key })

	var buf strings.Builder
	if err := tmpl.Execute(&buf, vars, nil); err != nil {
		t.Fatalf("per-render 变量通道渲染失败: %v", err)
	}
	if buf.String() != "P[L:k]" {
		t.Fatalf("每渲染变量表必须被 include 继承，期望 P[L:k]，实际 %q", buf.String())
	}

	if _, found := set.LookupGlobal("t"); found {
		t.Fatal("探针 Set 里出现了全局 t —— 变量通道被污染，结论不成立")
	}
}

// 执行期 t 的两种生产写法：直调与「先赋值再用」。
func TestJetContractAssignmentFormDependsOnChannel(t *testing.T) {
	set := memHTMLSet(t, map[string]string{
		"probe/direct.html":   `[{{ t("k", "兜底") }}]`,
		"probe/assign_t.html": `{{x := t("k", "兜底")}}[{{x}}]`,
	})
	injectGlobals(set)
	tf := func(key, fallback string) string { return "L:" + key }

	renderVars := func(name string) (string, error) {
		tmpl, err := set.GetTemplate(name)
		if err != nil {
			return "", err
		}
		vars := jet.VarMap{}
		vars.Set("t", tf)
		var buf strings.Builder
		err = tmpl.Execute(&buf, vars, nil)
		return buf.String(), err
	}

	for _, tc := range []struct{ name, tpl string }{
		{"直调形态", "probe/direct.html"},
		{"赋值形态", "probe/assign_t.html"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := renderVars(tc.tpl)
			if err != nil {
				t.Fatalf("%s渲染失败: %v", tc.name, err)
			}
			if out != "[L:k]" {
				t.Fatalf("%s输出 %q，期望 [L:k]", tc.name, out)
			}
		})
	}

	// 退役的数据通道反向证据：脚本 check-jet-translation-call-sites.sh 引用的
	// 「赋值右侧直调」语法错误仍由 Jet 触发。保留它，脚本的判据来源不落空。
	t.Run("数据通道赋值形态被 Jet 拒绝", func(t *testing.T) {
		badSet := memHTMLSet(t, map[string]string{
			"probe/assign_data.html": `{{x := .["t"]("k", "兜底")}}[{{x}}]`,
		})
		_, err := jcRender(t, badSet, "probe/assign_data.html", map[string]any{"t": tf})
		if err == nil {
			t.Fatal("数据通道的赋值形态竟然通过了，需重评门禁脚本的判据")
		}
		if !strings.Contains(err.Error(), "unary expression") {
			t.Fatalf("期望 unary expression 报错，实际 %v", err)
		}
	})
}

// 同一个 Set 上并发执行多语言请求：每个请求的 t 与 lang 必须只属于自己。
func TestJetContractConcurrentPerRequestTranslatorIsolated(t *testing.T) {
	set := memHTMLSet(t, map[string]string{
		"probe/lang.html": `[{{t("k", "兜底")}}|{{t("m", "兜底")}}|{{lang}}]`,
	})
	injectGlobals(set)
	tmpl, err := set.GetTemplate("probe/lang.html")
	if err != nil {
		t.Fatalf("取模板失败: %v", err)
	}

	langs := []string{"zh-CN", "en-US", "ja-JP", "de-DE"}
	const (
		goroutines = 8
		perRoutine = 40
	)
	errs := make(chan string, goroutines*len(langs))
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		for _, lang := range langs {
			wg.Add(1)
			go func(lang string) {
				defer wg.Done()

				vars := jet.VarMap{}
				vars.Set("lang", lang)
				vars.Set("t", func(key, fallback string) string {
					return lang + ":" + key
				})
				want := "[" + lang + ":k|" + lang + ":m|" + lang + "]"
				for n := 0; n < perRoutine; n++ {
					var buf strings.Builder
					if err := tmpl.Execute(&buf, vars, nil); err != nil {
						errs <- fmt.Sprintf("lang=%s 渲染失败: %v", lang, err)
						return
					}
					if buf.String() != want {
						errs <- fmt.Sprintf("语言串用：lang=%s want %q got %q", lang, want, buf.String())
						return
					}
				}
			}(lang)
		}
	}
	wg.Wait()
	close(errs)
	bad := 0
	for e := range errs {
		bad++
		if bad <= 5 {
			t.Errorf("%s", e)
		}
	}
	if bad > 0 {
		t.Fatalf("并发下语言串用/渲染失败 %d 次", bad)
	}
}
