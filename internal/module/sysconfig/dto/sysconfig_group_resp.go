package sysconfigdto

// GroupViewResp 是系统设置页里一个配置分组的回显事实：分组键、版号与当前数据。
type GroupViewResp struct {
	Key     string
	Version int64
	Data    map[string]any
}
