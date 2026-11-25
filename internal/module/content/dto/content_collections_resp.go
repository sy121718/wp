package contentdto

import "go_wp/pkg/builder/source"

// CollectionSchemasResp 是工作台读取的集合目录。
type CollectionSchemasResp struct {
	Collections []source.CollectionSchema `json:"collections"`
}
