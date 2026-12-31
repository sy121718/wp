package contenttemplateservice

import (
	"context"
	"embed"
	"go_wp/internal/builder/extensions/presets"
	"strconv"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	json "go_wp/pkg/jsonx"
)

//go:embed defaults/*.json
var defaultTemplateDocsFS embed.FS

func mustReadDefaultDoc(name string) string {
	b, err := defaultTemplateDocsFS.ReadFile("defaults/" + name)
	if err != nil {
		panic("缺少内置默认内容模板 defaults/" + name + ": " + err.Error())
	}
	return string(b)
}

var (
	defaultHeaderDocument         = mustReadDefaultDoc("header.json")
	defaultFooterDocument         = mustReadDefaultDoc("footer.json")
	defaultAnnouncementDocument   = mustReadDefaultDoc("announcement.json")
	defaultPopupDocument          = mustReadDefaultDoc("popup.json")
	defaultProductDetailDocument  = mustReadDefaultDoc("product_detail.json")
	defaultProductArchiveDoc      = mustReadDefaultDoc("product_archive.json")
	defaultProductCatArchiveDoc   = mustReadDefaultDoc("product_category_archive.json")
	defaultProductBrandArchiveDoc = mustReadDefaultDoc("product_brand_archive.json")
	defaultProductTagArchiveDoc   = mustReadDefaultDoc("product_tag_archive.json")
	defaultArticleDetailDocument  = mustReadDefaultDoc("article_detail.json")
	defaultArticleArchiveDoc      = mustReadDefaultDoc("article_archive.json")
	defaultArticleCatArchiveDoc   = mustReadDefaultDoc("article_category_archive.json")
	defaultCartDocument           = mustReadDefaultDoc("commerce_cart.json")
	defaultCheckoutDocument       = mustReadDefaultDoc("commerce_checkout.json")
	defaultOrdersDocument         = mustReadDefaultDoc("commerce_orders.json")
	defaultAccountDocument        = mustReadDefaultDoc("commerce_account.json")
	defaultSearchDocument         = mustReadDefaultDoc("system_search.json")
	defaultNotFoundDocument       = mustReadDefaultDoc("system_404.json")
)

// DeleteRequestOf 统一单条和批量删除表单的目标，拒绝混用两种输入形态。
func DeleteRequestOf(form *contenttemplatedto.DeleteForm) (*contenttemplatedto.BulkDeleteReq, error) {
	id := strings.TrimSpace(form.ID)
	if (id == "") == (len(form.IDs) == 0) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	if id != "" {
		return &contenttemplatedto.BulkDeleteReq{IDs: []string{id}}, nil
	}
	return &contenttemplatedto.BulkDeleteReq{IDs: form.IDs}, nil
}

// PresetRequestOf 用表单选择的实体和角色构造带初始文档的创建请求。
func PresetRequestOf(form *contenttemplatedto.TemplateCreateFormReq) (*contenttemplatedto.CreateReq, error) {
	name, entityType := strings.TrimSpace(form.Name), strings.TrimSpace(form.EntityType)
	if name == "" || entityType == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	role := resolveDefaultTemplateRole(entityType, form.TemplateRole)
	document := json.RawMessage(defaultTemplateDocument(entityType, role))
	if form.HeaderPreset != "" || form.FooterPreset != "" {
		if form.FromFields || role != "detail" || (form.HeaderPreset != "" && form.FooterPreset != "") {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
		choice := form.HeaderPreset
		if entityType == "footer" && choice == "" {
			choice = form.FooterPreset
		} else if entityType != "header" || form.FooterPreset != "" {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
		key, rawVersion, found := strings.Cut(choice, "@")
		version, err := strconv.Atoi(rawVersion)
		if !found || err != nil || version < 1 {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
		document, err = presets.ResolveStructurePreset(context.Background(), key, version, entityType)
		if err != nil {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
	}
	return &contenttemplatedto.CreateReq{
		EntityType: entityType, Name: name, TemplateRole: role,
		ProjectID:       strings.TrimSpace(form.ProjectID),
		FromFields:      form.FromFields,
		DraftDocument:   document,
		StructurePreset: form.HeaderPreset != "" || form.FooterPreset != "",
	}, nil
}

// ArticleDetailPreset 返回新建文章详情模板的初始文档。
func ArticleDetailPreset() json.RawMessage { return json.RawMessage(defaultArticleDetailDocument) }

func resolveDefaultTemplateRole(entityType, role string) string {
	r := strings.TrimSpace(role)
	if r != "" {
		return r
	}
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeCommerce:
		return contenttemplatecontract.TemplateRoleCart
	case contenttemplatecontract.EntityTypeSystem:
		return contenttemplatecontract.TemplateRoleNotFound
	case "article_category", "product_category", "product_brand", "product_tag":
		return contenttemplatecontract.TemplateRoleArchive
	default:
		return contenttemplatecontract.TemplateRoleDetail
	}
}

func defaultTemplateDocument(entityType, role string) string {
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeHeader:
		return defaultHeaderDocument
	case contenttemplatecontract.EntityTypeFooter:
		return defaultFooterDocument
	case contenttemplatecontract.EntityTypeAnnouncement:
		return defaultAnnouncementDocument
	case contenttemplatecontract.EntityTypePopup:
		return defaultPopupDocument
	case "product":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultProductArchiveDoc
		}
		return defaultProductDetailDocument
	case "article":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultArticleArchiveDoc
		}
		return defaultArticleDetailDocument
	case "article_category":
		return defaultArticleCatArchiveDoc
	case "product_category":
		return defaultProductCatArchiveDoc
	case "product_brand":
		return defaultProductBrandArchiveDoc
	case "product_tag":
		return defaultProductTagArchiveDoc
	case contenttemplatecontract.EntityTypeCommerce:
		switch role {
		case contenttemplatecontract.TemplateRoleCheckout:
			return defaultCheckoutDocument
		case contenttemplatecontract.TemplateRoleOrders:
			return defaultOrdersDocument
		case contenttemplatecontract.TemplateRoleAccount:
			return defaultAccountDocument
		default:
			return defaultCartDocument
		}
	case contenttemplatecontract.EntityTypeSystem:
		if role == contenttemplatecontract.TemplateRoleSearch {
			return defaultSearchDocument
		}
		return defaultNotFoundDocument
	default:
		return defaultArticleArchiveDoc
	}
}
