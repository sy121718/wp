package aiservice

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

func TestMarketFieldMatchesOriginalRule(t *testing.T) {
	rule := regexp.MustCompile(`^[\p{L}\p{M}0-9 .,()'-]{1,64}$`)
	check := func(s string) {
		t.Helper()
		if got, want := validMarketField(s), rule.MatchString(s); got != want {
			t.Fatalf("市场字段 %q 校验结果为 %t，原规则为 %t", s, got, want)
		}
	}
	for _, s := range []string{
		"", " ", " .,()'-0123456789", "Côte d'Ivoire", "東京", "हिन्दी", "a\u0301", "\u0301",
		"１", "٢", "Ⅲ", "中文，", "a\u200db", "A\n", "\t", "\x00", "😀", "�", "\xff", "a\xe4\xb8",
	} {
		check(s)
	}
	for i := 0; i < 128; i++ {
		check(string(rune(i)))
	}
	for _, r := range []string{"A", "界", "𠀀", "\u0301"} {
		for _, n := range []int{63, 64, 65} {
			check(strings.Repeat(r, n))
		}
	}
	// 混合合法前缀、任意 Unicode 码点和非法 UTF-8 字节。
	rng := rand.New(rand.NewPCG(13, 66))
	chars := []rune("AZazÉ你𠀀あ\u0301 123.,()'-")
	for range 2000 {
		s := make([]rune, 1+rng.IntN(66))
		for i := range s {
			s[i] = chars[rng.IntN(len(chars))]
		}
		i := rng.IntN(len(s))
		s[i] = rune(rng.IntN(0x110000))
		check(string(s))
		check(string(s[:i]) + "\xfe" + string(s[i+1:]))
	}
}
