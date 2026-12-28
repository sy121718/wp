package projectcontract

import "context"

// FeatureScopes 为功能管理页提供开放范围内的工程与站点，仅投影选择所需字段。
type FeatureScopes interface {
	FeatureReader
	ListFeatureProjects(context.Context, FeatureSet) ([]ProjectResp, error)
	ListFeatureSites(context.Context, string, FeatureSet) ([]SiteResp, error)
}
