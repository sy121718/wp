package aicontract

import "context"

// ExpertOption 只公开名称、基础角色与固定版本引用。不得将指令或参考资料送到选择器。
type ExpertOption struct {
	Ref, Name, Base string
}

// MarketExperts 在翻译原文的工程内检查当前账号。仅单次试写需要读取已隔离的角色偏好。
type MarketExperts interface {
	TranslationExperts(ctx context.Context, projectID, siteID, lang string) ([]ExpertOption, error)
	TranslationExpert(ctx context.Context, projectID, siteID, lang, ref string) (ExpertOption, string, error)
}
