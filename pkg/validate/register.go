package validate

import (
	"sync"

	validateprovider "go_wp/pkg/validate/provider"

	"github.com/go-playground/validator/v10"
)

var (
	instanceOnce sync.Once
	instance     *validator.Validate
	registerErr  error
)

var customRuleRegistrars = []func(v *validator.Validate) error{
	validateprovider.RegisterEmailRules,
}

func ensureInstance() (*validator.Validate, error) {
	instanceOnce.Do(func() {
		v := validator.New()
		// 本仓的校验标签叫 binding，不是 validator 默认的 validate。
		v.SetTagName("binding")
		for _, registerFn := range customRuleRegistrars {
			if err := registerFn(v); err != nil {
				registerErr = err
				return
			}
		}
		instance = v
	})
	if registerErr != nil {
		return nil, registerErr
	}
	return instance, nil
}

// Validate 用本包的校验器实例执行结构体 tag 校验（binding:"..."）。
//
// 与 RegisterCustomRules 共用同一份自定义规则注册，进程内只有一份配置。
func Validate(v any) error {
	inst, err := ensureInstance()
	if err != nil {
		return err
	}
	return inst.Struct(v)
}

func RegisterCustomRules() error {
	_, err := ensureInstance()
	return err
}
