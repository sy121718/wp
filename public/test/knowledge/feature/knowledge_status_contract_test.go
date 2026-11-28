package feature

import (
	"net/http"
	"testing"

	knowledgeenums "go_wp/internal/module/knowledge/enums"
	"go_wp/pkg/facing"
)

// 本文件钉住知识库业务错误声明的 HTTP 状态码。
//
// 出口是 view.FailScene：状态取自错误事实里声明的状态，handler 不自选。
// 因此「文档不存在被判成 500」「参数错被判成 404」这类回归必须在这里变红，
// 而不是等页面上出现一条内部错误提示。
func TestKnowledgeErrorStatusDeclarations(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want int
	}{
		{"invalid", knowledgeenums.ErrKnowledgeInvalid, http.StatusBadRequest},
		{"missing", knowledgeenums.ErrKnowledgeMissing, http.StatusNotFound},
		{"dependency", knowledgeenums.ErrKnowledgeDependency, http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := facing.StatusOf(knowledgeenums.Err(c.key))
			if !ok {
				t.Fatalf("%s 没有声明状态码，出口会按内部错误处理", c.key)
			}
			if got != c.want {
				t.Fatalf("%s 状态码 = %d，want %d", c.key, got, c.want)
			}
		})
	}

	if _, ok := facing.StatusOf(knowledgeenums.Err("kbUnknownKey")); ok {
		t.Fatal("未登记的 key 不该带状态码，出口应落到内部错误")
	}
}
