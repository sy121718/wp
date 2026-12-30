package core

import (
	"errors"
	"testing"
)

func TestAtomValidationUsesNormalizedProps(t *testing.T) {
	extraErr := errors.New("自定义校验失败")
	calls := 0
	a := Atom[legacyProbe]{Spec: AtomSpec[legacyProbe]{
		ValidateExtra: func(p *legacyProbe, id string) error {
			calls++
			if id != "button" || p.Label != "了解更多" {
				t.Fatalf("额外校验得到节点 %q 和旧字段归一后的文案 %q", id, p.Label)
			}
			return extraErr
		},
	}}
	n := &Node{ID: "button", Props: []byte(`{"buttonText":"了解更多"}`)}
	ids := map[string]bool{}
	if err := a.Validate(n, ids); !errors.Is(err, extraErr) || err.Error() != "节点 button: 自定义校验失败" {
		t.Fatalf("额外校验未保留节点与原始错误，得到 %v", err)
	}
	n.Props = []byte("{")
	if err := a.Validate(n, ids); err == nil || err.Error() != `节点 ID 重复: "button"` {
		t.Fatalf("重复节点应先于属性解码被拒绝，得到 %v", err)
	}
	if err := a.Validate(n, map[string]bool{}); err == nil || errors.Is(err, extraErr) {
		t.Fatalf("损坏的属性应在额外校验前被拒绝，得到 %v", err)
	}
	if calls != 1 {
		t.Fatalf("额外校验应只运行一次，实际运行 %d 次", calls)
	}
}
