package productservice

import (
	"context"
	inventorycontract "go_wp/internal/module/inventory/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"math"
	"strings"
)

var _ productcontract.VariantSnapshotPort = (*Service)(nil)

func (s *Service) VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*productcontract.VariantSnapshot, err error) {
	ids := dedupeNonEmpty(variantIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	variants, err := s.m.ListVariantsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	if len(variants) == 0 {
		return nil, nil
	}

	productIDs := make([]string, 0, len(variants))
	seen := make(map[string]bool, len(variants))
	for _, v := range variants {
		if !seen[v.ProductID] {
			seen[v.ProductID] = true
			productIDs = append(productIDs, v.ProductID)
		}
	}

	products, err := s.m.ListNameFactsByIDs(ctx, productIDs, projectID)
	if err != nil {
		return nil, err
	}
	nameOf := make(map[string]string, len(products))
	projectOf := make(map[string]string, len(products))
	for _, p := range products {
		nameOf[p.ID] = p.Name
		projectOf[p.ID] = p.ProjectID
	}
	facts := s.productSnapshotFacts(ctx, projectID, productIDs)

	refs := make([]inventorycontract.VariantWarehouseCostRef, 0, len(variants))
	for _, v := range variants {
		refs = append(refs, inventorycontract.VariantWarehouseCostRef{VariantID: v.ID})
	}
	costs := s.variantWarehouseCosts(ctx, projectID, refs)

	list = make([]*productcontract.VariantSnapshot, 0, len(variants))
	for _, v := range variants {

		ownerProject := projectOf[v.ProductID]
		if ownerProject == "" {
			continue
		}
		f := facts[v.ProductID]
		snapshot := &productcontract.VariantSnapshot{
			VariantID:    v.ID,
			ProductID:    v.ProductID,
			ProjectID:    ownerProject,
			ProductName:  nameOf[v.ProductID],
			VariantLabel: variantOptionLabel(v.OptionValues),
			SKU:          v.SKUCode,
			Price:        yuanToCents(v.Price),
			CostPrice:    costOf(costs, v.ID),
			Enabled:      v.Enabled,
		}
		if f != nil {
			snapshot.ProductType = f.ProductType
			snapshot.ImageURL = f.DefaultImage
			snapshot.IsBundle = f.ProductType == "bundle"
			snapshot.BrandSnapshot = f.BrandSnapshot
			snapshot.CategorySnapshot = f.CategorySnapshot
		}
		lines := productmodel.DecodeSKULines(v.SKULines)
		for _, l := range lines {
			snapshot.SKULines = append(snapshot.SKULines, productcontract.SKUVariantLine{SKUCode: l.SKUCode, Qty: l.Qty})
		}
		if len(snapshot.SKULines) == 0 && v.SKUCode != "" {
			snapshot.SKULines = []productcontract.SKUVariantLine{{SKUCode: v.SKUCode, Qty: 1}}
		}
		list = append(list, snapshot)
	}
	return list, nil
}

func variantOptionLabel(raw json.RawMessage) string {
	pairs := decodeOptionPairs(raw)
	if len(pairs) == 0 {
		return ""
	}
	vals := make([]string, 0, len(pairs))
	for _, p := range pairs {
		if strings.TrimSpace(p.Value) != "" {
			vals = append(vals, p.Value)
		}
	}
	return strings.Join(vals, " / ")
}

func yuanToCents(yuan float64) int64 {
	return int64(math.Round(yuan * 100))
}

func costOf(costs map[string]int64, variantID string) *int64 {
	cents, ok := costs[variantID]
	if !ok {
		return nil
	}
	value := cents
	return &value
}

func (s *Service) variantWarehouseCosts(ctx context.Context, projectID string, refs []inventorycontract.VariantWarehouseCostRef) map[string]int64 {
	out := make(map[string]int64, len(refs))
	if len(refs) == 0 {
		return out
	}
	if s.invSvc == nil {

		return out
	}
	costs, err := s.invSvc.ResolveVariantWarehouseCosts(ctx, projectID, refs)
	if err != nil {
		return out
	}
	for _, c := range costs {
		if c.CostPrice == nil {
			continue
		}
		out[c.VariantID] = yuanToCents(*c.CostPrice)
	}
	return out
}

func dedupeNonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

var _ productcontract.VariantAvailabilityLookupPort = (*Service)(nil)

const VariantAvailabilityLookupMaxIDs = 100

func (s *Service) VariantAvailabilities(ctx context.Context, projectID string, variantIDs []string) (out map[string]int, err error) {
	out = map[string]int{}
	ids := normalizeVariantIDs(variantIDs)
	if len(ids) == 0 {
		return out, nil
	}
	if s.availability == nil {
		return out, nil
	}

	pid := strings.TrimSpace(projectID)
	if pid == "" || !isUUID(pid) {
		return out, nil
	}

	avail, aerr := s.availability.AvailableQuantities(ctx, pid, ids)
	if aerr != nil {
		return nil, aerr
	}
	for id, n := range avail {
		if n < 0 {
			n = 0
		}
		out[id] = n
	}
	return out, nil
}

func normalizeVariantIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || !isUUID(id) {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) >= VariantAvailabilityLookupMaxIDs {
			break
		}
	}
	return out
}

func (s *Service) VariantSnapshotsInWarehouse(ctx context.Context, refs []productcontract.VariantWarehouseRef,
	projectID string) (list []*productcontract.VariantSnapshot, err error) {
	variantIDs := make([]string, 0, len(refs))
	warehouseOf := make(map[string]string, len(refs))
	for _, r := range refs {
		v := strings.TrimSpace(r.VariantID)
		if v == "" {
			continue
		}
		variantIDs = append(variantIDs, v)

		warehouseOf[v] = strings.TrimSpace(r.WarehouseID)
	}
	ids := dedupeNonEmpty(variantIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	variants, err := s.m.ListVariantsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	if len(variants) == 0 {
		return nil, nil
	}
	productIDs := make([]string, 0, len(variants))
	seen := make(map[string]bool, len(variants))
	for _, v := range variants {
		if !seen[v.ProductID] {
			seen[v.ProductID] = true
			productIDs = append(productIDs, v.ProductID)
		}
	}
	products, err := s.m.ListNameFactsByIDs(ctx, productIDs, projectID)
	if err != nil {
		return nil, err
	}
	nameOf := make(map[string]string, len(products))
	projectOf := make(map[string]string, len(products))
	for _, p := range products {
		nameOf[p.ID] = p.Name
		projectOf[p.ID] = p.ProjectID
	}
	facts := s.productSnapshotFacts(ctx, projectID, productIDs)

	costRefs := make([]inventorycontract.VariantWarehouseCostRef, 0, len(variants))
	for _, v := range variants {
		costRefs = append(costRefs, inventorycontract.VariantWarehouseCostRef{
			VariantID: v.ID, WarehouseID: warehouseOf[v.ID],
		})
	}
	costByKey := make(map[string]int64, len(costRefs))
	if s.invSvc != nil {
		if costs, cerr := s.invSvc.ResolveVariantWarehouseCosts(ctx, projectID, costRefs); cerr == nil {
			for _, c := range costs {
				if c.CostPrice == nil {
					continue
				}

				costByKey[c.VariantID+"|"+c.WarehouseID] = yuanToCents(*c.CostPrice)
			}
		}

	}
	list = make([]*productcontract.VariantSnapshot, 0, len(variants))
	for _, v := range variants {
		ownerProject := projectOf[v.ProductID]
		if ownerProject == "" {
			continue
		}
		costKey := v.ID + "|" + warehouseOf[v.ID]
		snapshot := &productcontract.VariantSnapshot{
			VariantID:    v.ID,
			ProductID:    v.ProductID,
			ProjectID:    ownerProject,
			ProductName:  nameOf[v.ProductID],
			VariantLabel: variantOptionLabel(v.OptionValues),
			SKU:          v.SKUCode,
			Price:        yuanToCents(v.Price),
			CostPrice:    costOf(costByKey, costKey),
			Enabled:      v.Enabled,
		}
		if f := facts[v.ProductID]; f != nil {
			snapshot.ProductType = f.ProductType
			snapshot.ImageURL = f.DefaultImage
			snapshot.IsBundle = f.ProductType == "bundle"
			snapshot.BrandSnapshot = f.BrandSnapshot
			snapshot.CategorySnapshot = f.CategorySnapshot
		}
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			snapshot.SKULines = append(snapshot.SKULines, productcontract.SKUVariantLine{SKUCode: l.SKUCode, Qty: l.Qty})
		}
		if len(snapshot.SKULines) == 0 && v.SKUCode != "" {
			snapshot.SKULines = []productcontract.SKUVariantLine{{SKUCode: v.SKUCode, Qty: 1}}
		}
		list = append(list, snapshot)
	}
	return list, nil
}

var _ productcontract.VariantSnapshotByWarehousePort = (*Service)(nil)

// productSnapshotFacts 取商品快照事实（类型/主图/分类/品牌名），并解析分类名称。
func (s *Service) productSnapshotFacts(ctx context.Context, projectID string, productIDs []string) map[string]*productSnapshotFact {
	out := make(map[string]*productSnapshotFact, len(productIDs))
	rows, err := s.m.ListProductSnapshotFacts(ctx, projectID, productIDs)
	if err != nil {
		return out
	}
	categoryNames := map[string]string{}
	categoryIDs := make([]string, 0)
	for _, r := range rows {
		out[r.ID] = &productSnapshotFact{
			ProductType: r.ProductType, DefaultImage: r.DefaultImage,
			CategoryIDs: decodeStrings(r.CategoryIDs), BrandID: ptrOrEmpty(r.BrandID),
		}
		categoryIDs = append(categoryIDs, out[r.ID].CategoryIDs...)
	}
	if len(categoryIDs) > 0 {
		if names, nerr := s.m.CategoryNamesByIDs(ctx, projectID, categoryIDs); nerr == nil {
			categoryNames = names
		}
	}
	brandIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.BrandID != nil && *r.BrandID != "" {
			brandIDs = append(brandIDs, *r.BrandID)
		}
	}
	brandNames := map[string]string{}
	if len(brandIDs) > 0 {
		if names, berr := s.m.BrandNamesByIDs(ctx, projectID, brandIDs); berr == nil {
			brandNames = names
		}
	}
	for _, f := range out {
		names := make([]string, 0, len(f.CategoryIDs))
		for _, cid := range f.CategoryIDs {
			if n := categoryNames[cid]; n != "" {
				names = append(names, n)
			}
		}
		f.BrandSnapshot = brandNames[f.BrandID]
		if b, jerr := json.Marshal(names); jerr == nil {
			f.CategorySnapshot = b
		} else {
			f.CategorySnapshot = json.RawMessage("[]")
		}
	}
	return out
}

type productSnapshotFact struct {
	ProductType      string
	DefaultImage     string
	CategoryIDs      []string
	BrandID          string
	CategorySnapshot json.RawMessage
	BrandSnapshot    string
}

func ptrOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
