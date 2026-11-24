package skillenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrSkillInvalid    = "skillInvalid"
	ErrSkillMissing    = "skillMissing"
	ErrSkillDisabled   = "skillDisabled"
	ErrSkillParams     = "skillParams"
	ErrSkillDependency = "skillDependency"
)

// Err 把 key 转成带状态码的业务错误事实。
func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrSkillInvalid, ErrSkillParams:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrSkillMissing:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrSkillDisabled:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrSkillDependency:
		return facing.WithStatus(err, http.StatusServiceUnavailable)
	}
	return err
}
