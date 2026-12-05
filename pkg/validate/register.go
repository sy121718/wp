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
