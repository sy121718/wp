package contentservice

import (
	"errors"

	contentcontract "go_wp/internal/module/content/contract"
	"go_wp/pkg/builder/core"
)

// NewCollectionRegistry 建一份集合源注册表，并把内容模块自己登记进去。
//
// 注册表是构建期共享设施（页面、自动发布、工作台都按同一份解析集合），
// 内容的登记在构造时就完成，其他模块（商品）由启动层随后 Register。
// 返回的第一个值恒非 nil，error 只用于注册失败。
func NewCollectionRegistry(svc contentcontract.ContentService) (core.CollectionRegistry, error) {
	reg := core.NewCollectionRegistry()
	if svc == nil {
		return reg, errors.New("内容服务为空，集合源注册表只建了空壳")
	}
	provider, ok := svc.(core.CollectionSourceProvider)
	if !ok {
		return reg, errors.New("内容模块未实现集合源契约（CollectionResolver + CollectionSchemaProvider）")
	}
	if err := reg.Register(provider); err != nil {
		return reg, err
	}
	return reg, nil
}

// NewEntitySourceRegistry 建一份实体源注册表，并把内容模块的实体类型登记进去。
func NewEntitySourceRegistry(svc contentcontract.ContentService) (core.EntitySourceRegistry, error) {
	reg := core.NewEntitySourceRegistry()
	if svc == nil {
		return reg, errors.New("内容服务为空，实体源注册表只建了空壳")
	}
	if err := svc.RegisterEntityTypes(reg); err != nil {
		return reg, err
	}
	return reg, nil
}
