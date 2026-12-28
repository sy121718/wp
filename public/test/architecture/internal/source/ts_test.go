package source

import "testing"

func TestTSCodeNonNullDivisionAndNegatedRegexp(t *testing.T) {
	for _, src := range []string{
		"const y = fact[key]! / maximum;",
		"const percent = count! / total! * 100;",
		"const ok = !/[//]/.test(path);",
	} {
		got, err := TSCode(src+" // 注释\nnext()", nil)
		if err != nil || got != src+"  \nnext()" {
			t.Errorf("%s 扫描后为 %q，错误 %v", src, got, err)
		}
	}
}
