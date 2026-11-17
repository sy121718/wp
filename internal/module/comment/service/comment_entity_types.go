package commentservice

import (
	commentcontract "go_wp/internal/module/comment/contract"
	contentcontract "go_wp/internal/module/content/contract"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
)

const contentArticleLabelKey = "admin.article.list.heading"

// EntityTypes 声明评论可挂载的实体类型：文案 key 与兜底串在此固定，由模板取词。
//
// 内容与商品两个模块的实体类型常量是唯一事实源；启动层把它交给 NewService。
func EntityTypes() []commentcontract.EntityType {
	return []commentcontract.EntityType{
		{
			Type:  contentcontract.EntityTypeArticle,
			Label: commentcontract.LabelPair{Key: contentArticleLabelKey, Fallback: "文章"},
		},
		{
			Type:  productcontract.EntityTypeProduct,
			Label: commentcontract.LabelPair{Key: productenums.ProductTranslationsEntityTypeProduct, Fallback: "商品"},
		},
	}
}
