package datarule

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"
)

var _ context.Context

var (
	ruleProviderMu sync.RWMutex
	ruleProvider   RuleProvider
)

func SetProvider(provider RuleProvider) {
	ruleProviderMu.Lock()
	ruleProvider = provider
	ruleProviderMu.Unlock()
}

func GetProvider() RuleProvider {
	ruleProviderMu.RLock()
	p := ruleProvider
	ruleProviderMu.RUnlock()
	return p
}

func RegisterPluginWithDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("数据库实例为 nil")
	}
	return db.Use(NewDataRulePlugin(GetProvider()))
}
