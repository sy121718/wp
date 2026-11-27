package core

import (
	"strings"
	"testing"
)

func TestValidateSpecMaxLenCountsCharacters(t *testing.T) {
	type nested struct {
		Text string `json:"text" ct:"text,maxlen=4"`
	}
	type props struct {
		Text   string `json:"text" ct:"text,maxlen=4"`
		Nested nested `json:"nested" ct:"group"`
	}
	for _, text := range []string{"", "abcd", "分类测试", "😀😃😄😁", "a分😀b"} {
		t.Run(text, func(t *testing.T) {
			for _, p := range []props{{Text: text}, {Nested: nested{Text: text}}} {
				if err := ValidateSpec(&p, "length"); err != nil {
					t.Fatalf("上限内应通过 %q: %v", text, err)
				}
			}
		})
	}
	for _, text := range []string{"abcde", "分类测试多", "😀😃😄😁😆", "a分😀bc"} {
		t.Run(text, func(t *testing.T) {
			for _, p := range []props{{Text: text}, {Nested: nested{Text: text}}} {
				if err := ValidateSpec(&p, "length"); err == nil || !strings.Contains(err.Error(), "上限 4 字符") {
					t.Fatalf("超一字符应报错 %q: %v", text, err)
				}
			}
		})
	}
}
