package contentcontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapContentService wiring.Key = "content.ContentService"

// CapCollectionRegistry 是构建期的集合源注册表（值类型 core.CollectionRegistry）。
// 注册表由内容模块创建并交出：内容、商品各自登记集合源，页面与自动发布实例
// 按同一个注册表解析集合。
const CapCollectionRegistry wiring.Key = "content.CollectionRegistry"

// CapEntitySourceRegistry 是构建期的实体源注册表（值类型 core.EntitySourceRegistry）。
// 内容登记文章类实体，商品登记商品实体，模板与自动发布据此读取实体字段。
const CapEntitySourceRegistry wiring.Key = "content.EntitySourceRegistry"
