package productservice

import (
	"bytes"
	"context"
	"strconv"

	"gorm.io/gorm"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
)

func (s *Service) ProductChanges(ctx context.Context, req *productdto.ProductChangesReq) (*editlog.History, error) {
	if req == nil || req.ID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	result, err := s.m.ProductChanges(ctx, projectID, req.ID, req.Page)
	return result, mapNotFound(err)
}

// 商品的私有编辑历史与跨实体审计各自限定字段，避免向后者传入正文和元数据。
type productEdits map[string]editlog.Entry

func (entries productEdits) add(ctx context.Context, before, after *productmodel.ProductEntity, source string) error {
	kind := "update"
	if before == nil {
		kind = "create"
		before = &productmodel.ProductEntity{}
	}
	var fields []editlog.Field
	add := func(key, old, current string) {
		if old != current {
			fields = append(fields, editlog.Summary(key, old, current))
		}
	}
	weight := func(value *float64) string {
		if value == nil {
			return ""
		}
		return strconv.FormatFloat(*value, 'f', -1, 64)
	}
	add("name", before.Name, after.Name)
	add("subtitle", before.Subtitle, after.Subtitle)
	add("slug", before.Slug, after.Slug)
	add("status", before.Status, after.Status)
	add("skuCode", before.SKUCode, after.SKUCode)
	add("sort", strconv.Itoa(before.Sort), strconv.Itoa(after.Sort))
	add("unit", before.Unit, after.Unit)
	add("weight", weight(before.Weight), weight(after.Weight))
	add("seoTitle", before.SEOTitle, after.SEOTitle)
	add("seoDescription", before.SEODescription, after.SEODescription)
	add("primaryCategoryId", masterdatacontract.FormatStringPtr(before.PrimaryCategoryID), masterdatacontract.FormatStringPtr(after.PrimaryCategoryID))
	add("brandId", masterdatacontract.FormatStringPtr(before.BrandID), masterdatacontract.FormatStringPtr(after.BrandID))
	add("extraBlockId", masterdatacontract.FormatStringPtr(before.ExtraBlockID), masterdatacontract.FormatStringPtr(after.ExtraBlockID))
	add("defaultPrice", masterdatacontract.FormatPricePtr(before.DefaultPrice), masterdatacontract.FormatPricePtr(after.DefaultPrice))
	add("defaultComparePrice", masterdatacontract.FormatPricePtr(before.DefaultComparePrice), masterdatacontract.FormatPricePtr(after.DefaultComparePrice))
	add("defaultImage", before.DefaultImage, after.DefaultImage)
	add("productType", before.ProductType, after.ProductType)

	for _, field := range []struct {
		key          string
		old, current json.RawMessage
	}{
		{"description", before.Description, after.Description},
		{"images", before.Images, after.Images},
		{"imageAlts", before.ImageAlts, after.ImageAlts},
		{"attributeIds", before.AttributeIDs, after.AttributeIDs},
		{"categoryIds", before.CategoryIDs, after.CategoryIDs},
		{"tagIds", before.TagIDs, after.TagIDs},
		{"relatedIds", before.RelatedIDs, after.RelatedIDs},
		{"customAttributes", before.CustomAttributes, after.CustomAttributes},
		{"bundleConfig", before.BundleConfig, after.BundleConfig},
		{"metadata", before.Metadata, after.Metadata},
	} {
		if bytes.Equal(field.old, field.current) {
			continue
		}
		old, err := productEditJSON(field.old)
		if err != nil {
			return err
		}
		current, err := productEditJSON(field.current)
		if err != nil {
			return err
		}
		if kind == "create" && (current == "{}" || current == "[]" || current == "null") {
			continue
		}
		add(field.key, old, current)
	}
	if len(fields) > 0 {
		entries[after.ID] = editlog.NewEntry(ctx, kind, source, fields)
	}
	return nil
}

// jsonb 返回的空格、转义和对象键顺序可能与提交值不同。
func productEditJSON(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	value := raw.Clone()
	if err := value.Format(json.ReorderRawObjects(true)); err != nil {
		return "", err
	}
	return string(value), nil
}

func (s *Service) recordProductEditTx(ctx context.Context, tx *gorm.DB, before, after *productmodel.ProductEntity) error {
	entries := productEdits{}
	if err := entries.add(ctx, before, after, ""); err != nil {
		return err
	}
	return s.m.AppendEditsTx(ctx, tx, after.ProjectID, entries)
}

// RecordBlockDocumentTx 在画布保存事务中只记录实际引用此描述画布的商品。
func (s *Service) RecordBlockDocumentTx(ctx context.Context, tx *gorm.DB, projectID, blockID string, before, after json.RawMessage) error {
	if blockID == "" || bytes.Equal(before, after) {
		return nil
	}
	ids, err := s.m.DescriptionBlockIDsForUpdateTx(ctx, tx, projectID, blockID)
	if err != nil || len(ids) == 0 {
		return err
	}
	entry := editlog.NewEntry(ctx, "visual", "canvas", []editlog.Field{editlog.Summary("bodyCanvas", string(before), string(after))})
	entries := make(productEdits, len(ids))
	for _, id := range ids {
		entries[id] = entry
	}
	return s.m.AppendEditsTx(ctx, tx, projectID, entries)
}
