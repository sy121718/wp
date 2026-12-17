package publish

import (
	"slices"
	"testing"
)

func TestNormalizePathList(t *testing.T) {
	if got := NormalizePathList(nil); got != nil {
		t.Fatalf("nil 输入应为 nil，实得 %#v", got)
	}
	if got := NormalizePathList([]string{" ", ""}); got != nil {
		t.Fatalf("全空输入应为 nil，实得 %#v", got)
	}
	got := NormalizePathList([]string{" /a ", "/b", "/a", "", "/b ", "/c"})
	if !slices.Equal(got, []string{"/a", "/b", "/c"}) {
		t.Fatalf("NormalizePathList = %#v", got)
	}
}
