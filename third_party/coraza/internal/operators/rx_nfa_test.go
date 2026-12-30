//go:build !coraza.disabled_operators.rx

package operators

import (
	"math"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestRXNFABoundaries(t *testing.T) {
	for _, row := range []struct {
		expr    string
		compact bool
	}{
		{strings.Repeat("a", 498), false},
		{strings.Repeat("a", 499), true},
		{"a{498}", false},
		{"a{499}", true},
		{"a{2,3}b{1,255}", true},
		{"a{1000}", true},
		{"^a{996}", false},
		{"^a{997}", true},
		{"(?m)^a{600}", true},
		{"a{1001}", false},
		{strings.Repeat("a", 512) + "(", false},
	} {
		got, err := compileRX(row.expr)
		want, stdErr := regexp.Compile(row.expr)
		if err != nil || stdErr != nil {
			if err == nil || stdErr == nil || err.Error() != stdErr.Error() {
				t.Fatalf("编译错误不一致 %v / %v", err, stdErr)
			}
			continue
		}
		if _, ok := got.(*rxNFA); ok != row.compact {
			t.Fatalf("表达式长度 %d，匹配器为 %T", len(row.expr), got)
		}
		if got.String() != want.String() {
			t.Fatal("未保留编译时表达式")
		}
	}
}

func TestRXNFAMediumParity(t *testing.T) {
	for _, expr := range []string{
		`(?m)^(文{499})(.)?$`,
		`(a{1,255}?)(b*)(c){0}`,
		`(?i)([ks]{500})(\b|$)`,
		`(?:([^\n]{500})|(文+))`,
	} {
		got := mustRXNFA(t, expr)
		want := regexp.MustCompile(expr)
		for _, text := range []string{
			"", "文", "aaabb", "abc", "开头\n" + strings.Repeat("文", 499) + "\xff\n",
			strings.Repeat("Kſ", 250), strings.Repeat("x", 501), strings.Repeat("a", 256) + "b",
		} {
			checkRXNFA(t, got, want, text)
		}
	}
}

func mustRXNFA(t *testing.T, expr string) *rxNFA {
	t.Helper()
	re, err := compileRX(expr)
	if err != nil {
		t.Fatal(err)
	}
	nfa, ok := re.(*rxNFA)
	if !ok {
		t.Fatalf("未使用紧凑程序，实际类型 %T", re)
	}
	return nfa
}

func checkRXNFA(t *testing.T, got *rxNFA, want *regexp.Regexp, text string) {
	t.Helper()
	ok, ref := got.MatchString(text), want.MatchString(text)
	a, b := got.FindStringSubmatchIndex(text), want.FindStringSubmatchIndex(text)
	if ok != ref || (a == nil) != (b == nil) || !slices.Equal(a, b) {
		t.Errorf("文本 %.80q 匹配 %v / %v，捕获 %v / %v", text, ok, ref, a, b)
	}
}

func TestRXNFAParity(t *testing.T) {
	// 长分支保证走大规则路径，同时让被测分支保持可读。
	pad := strings.Repeat("z", 1000)
	for _, expr := range []string{
		"(?:(a|ab)(b*)|" + pad + ")",
		"(?:(ab|a)(b*?)|" + pad + ")",
		"(?:(a*?)(b?)(c*)|" + pad + ")",
		"(?:(a?)*?(b*)|" + pad + ")",
		"(?:(a?)*b|" + pad + ")",
		"(?:(?P<first>a)(b)?(c)?(d)?(e)?(f)?(g)?(h)?(i)?(j)?(k)?(l)?|" + pad + ")(x){0}",
		"(?m)^(?:(a.*)$|" + pad + ")",
		"(?s)\\A(?:(.*?)(b.+)|" + pad + ")\\z",
		"(?i)(?:([sk])([[:alpha:]]*)|" + pad + ")",
		"(?:(\\b[a-z]+\\b)|(" + pad + "))",
		"(?:(\\B.\\B)|" + pad + ")",
		"(?:(\\p{Greek}*)([世界]+)|" + pad + ")",
		"(?:(.)(�*)|" + pad + ")",
		"(?:(?:[a-z]{2,5})*?a|" + pad + ")",
		"(前缀)(?:(a+)|" + pad + ")",
	} {
		t.Run(expr[:min(18, len(expr))], func(t *testing.T) {
			got := mustRXNFA(t, expr)
			want := regexp.MustCompile(expr)
			for _, text := range []string{
				"", "a", "aaaa", "ab", "aabbbbc", "abcdefghijkl", "a\nb\n", "x\nabc\n",
				"abc 123", "abcd_ef", "KſK", "ΣΩ世界", "前缀前缀aaaa", "x\xff\xfe", "\xff前缀a",
				pad, pad[1:], "a" + pad, "前缀" + pad,
			} {
				checkRXNFA(t, got, want, text)
			}
		})
	}
}

func TestRXNFACharTable(t *testing.T) {
	expr := strings.Repeat("x", 512) + `(\p{L}{1000})`
	got := mustRXNFA(t, expr)
	tree, err := syntax.Parse(`\p{L}`, syntax.Perl)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.chars) != len(tree.Rune) {
		t.Fatalf("重复字符类未共享，表长 %d，单个字符类 %d", len(got.chars), len(tree.Rune))
	}
	checkRXNFA(t, got, regexp.MustCompile(expr), strings.Repeat("x", 512)+strings.Repeat("世", 1000))

	// 互不相邻的字符各占一对区间端点，超过紧凑指令的长度上限。
	var large strings.Builder
	large.WriteString("([")
	for i := 0; i <= math.MaxUint16; i += 2 {
		large.WriteRune(0x10000 + rune(i))
	}
	large.WriteString("]{500})")
	fallback, err := compileRX(large.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := fallback.(*regexp.Regexp); !ok {
		t.Fatal("字符表长度越界时未回退到标准库")
	}
	text := strings.Repeat("\U00010000", 500)
	if idx := fallback.FindStringSubmatchIndex(text); !slices.Equal(idx, []int{0, len(text), 0, len(text)}) {
		t.Fatalf("超长字符表的捕获下标错误 %v", idx)
	}
}

func TestRXNFAShared(t *testing.T) {
	expr := "(?i)(?:(a+)(b?)(c)|" + strings.Repeat("z", 1000) + ")"
	got := mustRXNFA(t, expr)
	want := regexp.MustCompile(expr)
	w := &rxWork{seen: make([]uint32, len(got.inst)), epoch: math.MaxUint32 - 1}
	for i := range w.seen {
		w.seen[i] = 1
	}
	if !got.search(w, "abc") {
		t.Fatal("代数回绕后仍使用旧的访问标记")
	}
	keep := got.FindStringSubmatchIndex("aaabc")
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Go(func() {
			for j := 0; j < 100; j++ {
				checkRXNFA(t, got, want, []string{"xabc", "aC", "abc", "bC", ""}[(i+j)%5])
			}
		})
	}
	group.Wait()
	if !slices.Equal(keep, want.FindStringSubmatchIndex("aaabc")) {
		t.Fatal("后续请求覆盖了之前返回的捕获下标")
	}
}
