package userdto

// CustomerBasicFilter 是客户轻量全量读口的状态过滤与安全上限。
type CustomerBasicFilter struct {
	Status *int
	Limit  int
}
