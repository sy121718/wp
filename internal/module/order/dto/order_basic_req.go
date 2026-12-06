package orderdto

import "time"

// OrderBasicFilter 是订单全量轻量投影读口的安全边界过滤条件（避免大表无上限扫描 OOM）。
type OrderBasicFilter struct {
	Status      string
	Statuses    []string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	Limit       int
}
