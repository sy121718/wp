package validate

import (
	"errors"
	"testing"
)

func TestPointerCheckCombinators(t *testing.T) {
	var (
		errReq   = errors.New("ErrNameReq")
		errMax   = errors.New("ErrNameMax")
		errRange = errors.New("ErrSortRange")
		errMode  = errors.New("ErrBadMode")
	)

	type demoReq struct {
		Name string
		Sort int
		Mode string
		Tags []string
	}

	validateDemo := func(r *demoReq) error {
		return Check(
			RequireString(&r.Name, errReq),
			MaxRunes(&r.Name, 5, errMax),
			Between(&r.Sort, 0, 100, errRange),
			OneOf(&r.Mode, errMode, "draft", "live"),
			Each(r.Tags, func(_ int, tag *string) error {
				return RequireString(tag, errReq)
			}),
		)
	}

	if got := validateDemo(&demoReq{Name: "   "}); !errors.Is(got, errReq) {
		t.Fatalf("空白名称应返回 errReq: got=%v", got)
	}
	if got := validateDemo(&demoReq{Name: "一二三四五六", Sort: 1, Mode: "live"}); !errors.Is(got, errMax) {
		t.Fatalf("超长中文字符数应返回 errMax: got=%v", got)
	}
	if got := validateDemo(&demoReq{Name: "合法", Sort: 101, Mode: "live"}); !errors.Is(got, errRange) {
		t.Fatalf("越界数值应返回 errRange: got=%v", got)
	}
	if got := validateDemo(&demoReq{Name: "合法", Sort: 10, Mode: "other"}); !errors.Is(got, errMode) {
		t.Fatalf("非法枚举应返回 errMode: got=%v", got)
	}
	if got := validateDemo(&demoReq{Name: "合法", Sort: 10, Mode: "draft", Tags: []string{"ok", ""}}); !errors.Is(got, errReq) {
		t.Fatalf("切片空元素应返回 errReq: got=%v", got)
	}
	if got := validateDemo(&demoReq{Name: "合法名称", Sort: 10, Mode: "live", Tags: []string{"a"}}); got != nil {
		t.Fatalf("合法输入不应报错: %v", got)
	}
}
