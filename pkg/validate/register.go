package validate

import (
	"sync"

	validateprovider "go_wp/pkg/validate/provider"

	"github.com/go-playground/validator/v10"
)

var (
	registerOnce sync.Once
	registerErr  error
)

var customRuleRegistrars = []func(v *validator.Validate) error{
	validateprovider.RegisterEmailRules,
}

// Validate 用本包的校验器实例执行结构体 tag 校验（binding:"..."）。
//
// 与 RegisterCustomRules 共用同一份自定义规则注册，进程内只有一份配置。
func Validate(v any) error {
	if err := RegisterCustomRules(); err != nil {
		return err
	}
	instanceOnce.Do(func() {
		instance = validator.New()
		// 本仓的校验标签叫 binding，不是 validator 默认的 validate。
		instance.SetTagName("binding")
		for _, fn := range customRuleRegistrars {
			_ = fn(instance)
		}
	})
	return instance.Struct(v)
}

var (
	instanceOnce sync.Once
	instance     *validator.Validate
)

func RegisterCustomRules() error {
	registerOnce.Do(func() {
		// 底座自带一个校验器实例：校验不再借道框架的全局单例，
		// 注册的自定义规则只影响本包的实例，进程内也没有隐式的第二份配置。
		v := validator.New()
		for _, registerFn := range customRuleRegistrars {
			if err := registerFn(v); err != nil {
				registerErr = err
				return
			}
		}
	})
	return registerErr
}
