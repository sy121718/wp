package core

// EmbeddedComponentSetKey 仅由内嵌组件模板集在装配时声明。自定义加载器和磁盘模板不能跨请求缓存。
const EmbeddedComponentSetKey = "__skyEmbeddedComponents"

// CachePolicy 决定一个组件的编译产物能否进入节点级缓存。
//
// 默认是「不可缓存」：只有显式声明 Cacheable 的组件才会被缓存。
// 判定理由必须是「输出只由 props + 主题 + 语言 + 工程决定」——
// 依赖站点数据、内容实体、购物车/会话、随机数或当前时间的组件一律留在渲染路径上。
type CachePolicy struct {
	Cacheable bool
}

// CachePolicyProvider 由组件自行声明缓存策略（可选接口，不实现即不可缓存）。
type CachePolicyProvider interface {
	CachePolicy() CachePolicy
}

// CachePolicyOf 返回组件的缓存策略；未注册或未声明一律不可缓存。
func CachePolicyOf(componentType string) CachePolicy {
	comp, err := Lookup(componentType)
	if err != nil || comp == nil {
		return CachePolicy{}
	}
	if provider, ok := comp.(CachePolicyProvider); ok {
		return provider.CachePolicy()
	}
	return CachePolicy{}
}
