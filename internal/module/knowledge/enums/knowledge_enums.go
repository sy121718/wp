package knowledgeenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrKnowledgeInvalid    = "kbInvalid"
	ErrKnowledgeMissing    = "kbMissing"
	ErrKnowledgeDependency = "kbDependency"
)

// Err 把 key 转成业务错误事实。
func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrKnowledgeInvalid:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrKnowledgeMissing:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrKnowledgeDependency:
		return facing.WithStatus(err, http.StatusServiceUnavailable)
	}
	return err
}
