package feature

import (
	"net/http"
	"testing"

	skilleenums "go_wp/internal/module/skill/enums"
	"go_wp/pkg/facing"
)

// 本文件钉住技能模块业务错误声明的 HTTP 状态码（含停用 = 409 这种易被写成 400 的分支）。
func TestSkillErrorStatusDeclarations(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want int
	}{
		{"invalid", skilleenums.ErrSkillInvalid, http.StatusBadRequest},
		{"params", skilleenums.ErrSkillParams, http.StatusBadRequest},
		{"missing", skilleenums.ErrSkillMissing, http.StatusNotFound},
		{"disabled", skilleenums.ErrSkillDisabled, http.StatusConflict},
		{"dependency", skilleenums.ErrSkillDependency, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := facing.StatusOf(skilleenums.Err(c.key))
			if !ok {
				t.Fatalf("%s 没有声明状态码，出口会按内部错误处理", c.key)
			}
			if got != c.want {
				t.Fatalf("%s 状态码 = %d，want %d", c.key, got, c.want)
			}
		})
	}

	if _, ok := facing.StatusOf(skilleenums.Err("skillUnknownKey")); ok {
		t.Fatal("未登记的 key 不该带状态码，出口应落到内部错误")
	}
}
