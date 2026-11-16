package datarule

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

var _ context.Context

var ruleProvider RuleProvider

func SetProvider(provider RuleProvider) {
	ruleProvider = provider
}

func GetProvider() RuleProvider {
	return ruleProvider
}

func RegisterPluginWithDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("数据库实例为 nil")
	}
	return db.Use(NewDataRulePlugin(ruleProvider))
}
