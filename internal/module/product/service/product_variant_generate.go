package productservice

import (
	"cmp"
	"context"
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"

	"gorm.io/gorm"
)

const (
	MaxVariationDimensions = 4

	MaxVariantCombinations = 200
)

type optionPair struct {
	Key   string
	Value string
}

type variationDimension struct {
	group  *productmodel.ProductAttributeEntity
	values []productdto.AttributeValueResp
}

func (s *Service) GenerateVariants(ctx context.Context, req *productdto.GenerateVariantsReq) (res *productdto.GenerateVariantsResp, err error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, gerr := s.resolveProjectID(ctx, req.ProjectID)
	if gerr != nil {
		return nil, gerr
	}
	p, gerr := s.m.Get(ctx, req.ProductID, projectID)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	attrs, aerr := s.m.ListAttributesByIDs(ctx, decodeStrings(p.AttributeIDs), projectID)
	if aerr != nil {
		return nil, aerr
	}
	dims, derr := buildVariationDimensions(p, attrs, req.Selections)
	if derr != nil {
		return nil, derr
	}
	total := combinationCount(dims)
	if total > MaxVariantCombinations {
		return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationCountLimit),
			i18n.ErrorDetail(productenums.DetailVariationCountExceed,
				"n", strconv.Itoa(total), "max", strconv.Itoa(MaxVariantCombinations)))
	}

	now := time.Now().UTC()
	existing, lerr := s.m.ListVariants(ctx, p.ID)
	if lerr != nil {
		return nil, lerr
	}

	taken := map[string]bool{}
	skus := map[string]bool{}
	var carrier *productmodel.VariantEntity
	for _, v := range existing {
		if v.SKUCode != "" {
			skus[v.SKUCode] = true
		}
		pairs := decodeOptionPairs(v.OptionValues)
		if len(pairs) == 0 {

			if carrier == nil || v.CreatedAt.Before(carrier.CreatedAt) {
				carrier = v
			}
			continue
		}
		taken[optionKey(pairs)] = true
	}

	container, cerr := resolveContainerSKU(p, existing, "")
	if cerr != nil {
		return nil, cerr
	}

	groupOrder := attributeGroupOrder(p, attrs)

	res = &productdto.GenerateVariantsResp{
		ProductID: p.ID, Total: total, Variants: []*productdto.VariantResp{},
	}
	var updated, created []*productmodel.VariantEntity

	var carrierBefore masterdatacontract.FieldSnapshot
	if carrier != nil {
		carrierBefore = variantChangeSnapshot(carrier, nil)
	}
	for i, pairs := range expandCombinations(dims) {
		key := optionKey(pairs)
		if taken[key] {

			res.Skipped++
			continue
		}
		taken[key] = true
		raw := encodeOptionPairs(pairs)
		if carrier != nil {
			carrier.OptionValues = raw
			carrier.UpdatedAt = now
			updated = append(updated, carrier)

			carrier = nil
			res.Adopted++
			continue
		}

		v, verr := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{
			ProductID: p.ID, OptionValues: raw, Sort: i, SKUCode: uniqueVariantSKU(variantSKUCode(container, raw, groupOrder), skus),
		})
		if verr != nil {
			return nil, verr
		}

		skus[v.SKUCode] = true
		created = append(created, v)
	}

	changeInputs := make([]*masterdatacontract.ChangeInput, 0, len(created)+len(updated))
	for _, v := range updated {
		changeInputs = append(changeInputs, variantChangeInput(p.ProjectID, v, masterdataenums.ActionUpdate,
			masterdataenums.OriginVariantGenerate, req.OperatorID, carrierBefore, variantChangeSnapshot(v, nil)))
	}
	for _, v := range created {
		changeInputs = append(changeInputs, variantChangeInput(p.ProjectID, v, masterdataenums.ActionCreate,
			masterdataenums.OriginVariantGenerate, req.OperatorID, nil, variantChangeSnapshot(v, nil)))
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, p.ProjectID); serr != nil {
			return serr
		}
		if xerr := s.m.SaveVariantsTx(tx, updated, created); xerr != nil {
			return xerr
		}

		if err := s.recordChangesTx(ctx, tx, changeInputs...); err != nil {
			return err
		}
		_, err := s.recalcAutoTagsTx(ctx, tx, p.ProjectID)
		return err
	}); err != nil {
		return nil, err
	}
	res.Created = len(created)
	after, rerr := s.m.ListVariants(ctx, p.ID)
	if rerr != nil {
		return nil, rerr
	}
	for _, v := range after {
		res.Variants = append(res.Variants, toVariantResp(v))
	}

	if err := s.fillVariantAvailability(ctx, p.ProjectID, res.Variants); err != nil {
		return nil, err
	}
	return res, nil
}

func buildVariationDimensions(p *productmodel.ProductEntity, attrs []*productmodel.ProductAttributeEntity, selections []productdto.VariantSelectionReq) (dims []variationDimension, err error) {
	byID := make(map[string]*productmodel.ProductAttributeEntity, len(attrs))
	for _, a := range attrs {
		byID[a.ID] = a
	}
	picked := map[string][]string{}
	seenSel := map[string]bool{}
	for _, sel := range selections {
		id := strings.TrimSpace(sel.AttributeID)
		if id == "" {
			continue
		}
		picked[id] = append(picked[id], sel.ValueIDs...)
		if seenSel[id] {
			continue
		}
		seenSel[id] = true
		if a, ok := byID[id]; !ok || !a.IsVariation {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationAttributeInvalid),
				i18n.ErrorDetail(productenums.DetailVariationAttributeUnreferenced, "attribute", id))
		}
	}
	for _, id := range decodeStrings(p.AttributeIDs) {
		a, ok := byID[id]
		if !ok || !a.IsVariation {
			continue
		}
		enabled := enabledAttributeValues(a)
		if len(enabled) == 0 {

			continue
		}
		wanted, hit := picked[id]
		if !hit {

			dims = append(dims, variationDimension{group: a, values: enabled})
			continue
		}
		chosen, cerr := pickAttributeValues(a, enabled, wanted)
		if cerr != nil {
			return nil, cerr
		}
		if len(chosen) == 0 {
			continue
		}
		dims = append(dims, variationDimension{group: a, values: chosen})
	}
	if len(dims) == 0 {
		return nil, productenums.Err(productenums.ErrVariationNoDimension)
	}
	if len(dims) > MaxVariationDimensions {
		return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationDimensionLimit),
			i18n.ErrorDetail(productenums.DetailVariationDimensionExceed,
				"n", strconv.Itoa(len(dims)), "max", strconv.Itoa(MaxVariationDimensions)))
	}
	return dims, nil
}

func enabledAttributeValues(a *productmodel.ProductAttributeEntity) (out []productdto.AttributeValueResp) {
	out = []productdto.AttributeValueResp{}
	for _, v := range normalizeValuesFromRaw(a.Values) {
		if v.Enabled {
			out = append(out, v)
		}
	}
	return out
}

func pickAttributeValues(a *productmodel.ProductAttributeEntity, enabled []productdto.AttributeValueResp, wanted []string) (out []productdto.AttributeValueResp, err error) {
	enabledSet := make(map[string]bool, len(enabled))
	for _, v := range enabled {
		enabledSet[v.ID] = true
	}
	want := map[string]bool{}
	for _, id := range wanted {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if !enabledSet[id] {
			return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationValueInvalid),
				i18n.ErrorDetail(productenums.DetailVariationValueNotEnabled, "attribute", a.Key, "value", id))
		}
		want[id] = true
	}
	out = []productdto.AttributeValueResp{}
	for _, v := range enabled {
		if want[v.ID] {
			out = append(out, v)
		}
	}
	return out, nil
}

func combinationCount(dims []variationDimension) int {
	total := 1
	for _, d := range dims {
		total *= len(d.values)
	}
	return total
}

func expandCombinations(dims []variationDimension) (out [][]optionPair) {
	if len(dims) == 0 {
		return nil
	}
	idx := make([]int, len(dims))
	for {
		pairs := make([]optionPair, len(dims))
		for i, d := range dims {
			pairs[i] = optionPair{Key: d.group.Key, Value: attributeValueCode(d.values[idx[i]])}
		}
		out = append(out, pairs)
		i := len(dims) - 1
		for i >= 0 {
			idx[i]++
			if idx[i] < len(dims[i].values) {
				break
			}
			idx[i] = 0
			i--
		}
		if i < 0 {
			break
		}
	}
	return out
}

func decodeOptionPairs(raw json.RawMessage) []optionPair {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil || len(m) == 0 {
		return nil
	}
	out := make([]optionPair, 0, len(m))
	for k, v := range m {
		out = append(out, optionPair{Key: k, Value: v})
	}
	slices.SortFunc(out, func(a, b optionPair) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

func optionKey(pairs []optionPair) string {
	sorted := make([]optionPair, len(pairs))
	copy(sorted, pairs)
	slices.SortFunc(sorted, func(a, b optionPair) int { return cmp.Compare(a.Key, b.Key) })
	// 属性名和值可以包含分隔符，结构化编码避免不同规格撞键。
	return string(encodeOptionPairs(sorted))
}

func encodeOptionPairs(pairs []optionPair) json.RawMessage {
	var b strings.Builder
	b.WriteByte('{')
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(p.Key)
		v, _ := json.Marshal(p.Value)
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return json.RawMessage(b.String())
}

func attributeGroupOrder(p *productmodel.ProductEntity, attrs []*productmodel.ProductAttributeEntity) map[string]int {
	byID := make(map[string]*productmodel.ProductAttributeEntity, len(attrs))
	for _, a := range attrs {
		byID[a.ID] = a
	}
	order := make(map[string]int, len(attrs))
	next := 0
	for _, id := range decodeStrings(p.AttributeIDs) {
		a, ok := byID[id]
		if !ok {
			continue
		}
		if _, dup := order[a.Key]; dup {
			continue
		}
		order[a.Key] = next
		next++
	}

	for _, a := range attrs {
		if _, ok := order[a.Key]; !ok {
			order[a.Key] = next
			next++
		}
	}
	return order
}

func variantSKUCode(container string, optionValues json.RawMessage, groupOrder map[string]int) string {
	pairs := decodeOptionPairs(optionValues)
	if len(pairs) == 0 {
		return container
	}
	pairs = sortedOptionPairs(pairs, groupOrder)
	segments := make([]string, 0, len(pairs))
	for _, p := range pairs {
		segments = append(segments, skuSegment(p.Value))
	}
	return container + skuSeparator + strings.Join(segments, skuSeparator) + VariantSKUSuffix
}

func uniqueVariantSKU(base string, taken map[string]bool) string {
	if !taken[base] {
		return base
	}
	body := strings.TrimSuffix(base, VariantSKUSuffix)
	for i := 2; i < maxSKUProbe; i++ {
		candidate := fmt.Sprintf("%s%s%d%s", body, skuSeparator, i, VariantSKUSuffix)
		if !taken[candidate] {
			return candidate
		}
	}
	return base
}

func containerSKUOfVariants(variants []*productmodel.VariantEntity) string {
	var earliest *productmodel.VariantEntity
	for _, v := range variants {
		if strings.TrimSpace(v.SKUCode) == "" {
			continue
		}
		if earliest == nil || v.CreatedAt.Before(earliest.CreatedAt) ||
			(v.CreatedAt.Equal(earliest.CreatedAt) && v.ID < earliest.ID) {
			earliest = v
		}
	}
	if earliest == nil {
		return ""
	}
	return earliest.SKUCode
}

func attributeValueCode(v productdto.AttributeValueResp) string {
	if code := strings.TrimSpace(v.Key); code != "" {
		return code
	}
	return "v" + shortHash(v.ID)
}

func skuSegment(value string) string {
	v := strings.TrimSpace(value)
	if v != "" && isSKUASCII(v) {
		return v
	}
	return "v" + shortHash(v)
}

func isSKUASCII(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

func shortHash(s string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return fmt.Sprintf("%08x", h.Sum32())
}

func (s *Service) PreviewVariantCombinations(ctx context.Context, req *productdto.PreviewVariantReq) (res *productdto.PreviewVariantResp, err error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "append"
	}
	if (mode != "append" && mode != "sync" && mode != "reset") || len(req.OptionValues) != len(req.SKUCodes) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	selections := make([]productdto.VariantSelectionReq, 0, len(req.Attributes))
	for _, id := range slices.Sorted(maps.Keys(req.Attributes)) {
		selections = append(selections, productdto.VariantSelectionReq{AttributeID: id, ValueIDs: req.Attributes[id]})
	}
	projectID, gerr := s.resolveProjectID(ctx, req.ProjectID)
	if gerr != nil {
		return nil, gerr
	}
	p, gerr := s.m.Get(ctx, req.ProductID, projectID)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	attrs, aerr := s.m.ListAttributesByIDs(ctx, decodeStrings(p.AttributeIDs), projectID)
	if aerr != nil {
		return nil, aerr
	}
	dims, derr := buildVariationDimensions(p, attrs, selections)
	if derr != nil {
		return nil, derr
	}
	total := combinationCount(dims)
	if total > MaxVariantCombinations {
		return nil, fmt.Errorf("%w: %s", productenums.Err(productenums.ErrVariationCountLimit),
			i18n.ErrorDetail(productenums.DetailVariationCountExceed,
				"n", strconv.Itoa(total), "max", strconv.Itoa(MaxVariantCombinations)))
	}
	existing, lerr := s.m.ListVariants(ctx, p.ID)
	if lerr != nil {
		return nil, lerr
	}
	container, cerr := resolveContainerSKU(p, existing, "")
	if cerr != nil {
		return nil, cerr
	}
	groupOrder := attributeGroupOrder(p, attrs)

	return planVariantPreview(req, mode, expandCombinations(dims), existing, container, groupOrder)
}

func planVariantPreview(req *productdto.PreviewVariantReq, mode string, combinations [][]optionPair, existing []*productmodel.VariantEntity, container string, groupOrder map[string]int) (*productdto.PreviewVariantResp, error) {
	result := &productdto.PreviewVariantResp{ProductID: req.ProductID, Mode: mode, Total: len(combinations), Rows: []productdto.VariantPreviewResp{}, RemoveIndices: []int{}}
	desired := make(map[string]bool, len(combinations))
	for _, pairs := range combinations {
		desired[optionKey(pairs)] = true
	}
	seen := map[string]bool{}
	taken := map[string]bool{}
	// 重建编辑清单不能重建同规格的持久化实体，否则会丢失价格、库存和购买规则关联。
	saved := make(map[string]*productmodel.VariantEntity, len(existing))
	for _, v := range existing {
		taken[strings.TrimSpace(v.SKUCode)] = true
		key := optionKey(decodeOptionPairs(v.OptionValues))
		saved[key] = v
		if mode == "append" {
			seen[key] = true
		}
	}
	for i, raw := range req.OptionValues {
		var values map[string]*string
		if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		pairs := make([]optionPair, 0, len(values))
		for k, v := range values {
			if strings.TrimSpace(k) == "" || v == nil || strings.TrimSpace(*v) == "" {
				return nil, productenums.Err(productenums.ErrInvalidParam)
			}
			pairs = append(pairs, optionPair{Key: k, Value: *v})
		}
		key := optionKey(pairs)
		if mode == "reset" || (mode == "sync" && !desired[key]) {
			result.RemoveIndices = append(result.RemoveIndices, i)
			continue
		}
		if mode == "sync" && seen[key] {
			return nil, productenums.Err(productenums.ErrVariantListDuplicated)
		}
		seen[key] = true
		taken[normalizeVariantSKU(req.SKUCodes[i])] = true
	}
	for _, pairs := range combinations {
		key := optionKey(pairs)
		if seen[key] {
			result.Skipped++
			continue
		}
		seen[key] = true
		if v := saved[key]; v != nil {
			result.Rows = append(result.Rows, productdto.VariantPreviewResp{VariantID: v.ID, OptionValues: v.OptionValues, SKUCode: v.SKUCode})
			continue
		}
		raw := encodeOptionPairs(pairs)
		code := uniqueVariantSKU(variantSKUCode(container, raw, groupOrder), taken)
		if taken[code] {
			return nil, productenums.Err(productenums.ErrSkuTaken)
		}
		taken[code] = true
		result.Rows = append(result.Rows, productdto.VariantPreviewResp{OptionValues: raw, SKUCode: code})
	}
	return result, nil
}

// SynthesizeVariantsFromSKUs 从 SKU 目录多选合成变量：
// 每个 SKU 生成一条变量，option_values={属性名: SKU}，sku_lines=[{该 SKU,1}]。
func (s *Service) SynthesizeVariantsFromSKUs(ctx context.Context, req *productdto.SynthesizeVariantsReq) (*productdto.SaveVariantListResp, error) {
	if req == nil || strings.TrimSpace(req.ProductID) == "" || !slices.ContainsFunc(req.SKUCodes, func(code string) bool { return strings.TrimSpace(code) != "" }) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	p, gerr := s.m.Get(ctx, req.ProductID, pid)
	if gerr != nil {
		return nil, mapNotFound(gerr)
	}
	attrName := strings.TrimSpace(req.AttributeName)
	if attrName == "" {
		attrName = "SKU"
	}
	// 直接按提交编码读取，不能用选择器的目录首屏代替。未建档草稿仍可使用编码，读取失败则停止。
	var specOf map[string]string
	if s.invSvc != nil {
		specOf, err = s.invSvc.ActiveSKUSpecs(ctx, pid, req.SKUCodes)
		if err != nil {
			return nil, err
		}
	}
	existing, lerr := s.m.ListVariants(ctx, p.ID)
	if lerr != nil {
		return nil, lerr
	}
	seen := map[string]bool{}
	skus := map[string]bool{}
	bySKU := map[string]*productmodel.VariantEntity{}
	updated := make([]*productmodel.VariantEntity, 0, 2)
	updatedSet := map[string]bool{}
	for _, v := range existing {
		seen[optionKey(decodeOptionPairs(v.OptionValues))] = true
		code := strings.ToUpper(strings.TrimSpace(v.SKUCode))
		if code != "" {
			skus[code] = true
			if _, ok := bySKU[code]; !ok {
				bySKU[code] = v
			}
		}
	}
	created := make([]*productmodel.VariantEntity, 0, len(req.SKUCodes))
	for _, raw := range req.SKUCodes {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		// 若已有同 SKU 的占位变体但 sku_lines 为空，直接为其补齐 SKU 构成，避免跳过后无法上架。
		if ev := bySKU[code]; ev != nil {
			if len(productmodel.DecodeSKULines(ev.SKULines)) == 0 {
				ev.SKULines = productmodel.EncodeSKULines([]productmodel.SKULine{{SKUCode: code, Qty: 1}})
				if !updatedSet[ev.ID] {
					updated = append(updated, ev)
					updatedSet[ev.ID] = true
				}
			}
			continue
		}
		val := strings.TrimSpace(specOf[code])
		if val == "" {
			val = code
		}
		opts, jerr := json.Marshal(map[string]string{attrName: val})
		if jerr != nil {
			return nil, jerr
		}
		if seen[optionKey(decodeOptionPairs(opts))] {
			continue
		}
		v, verr := s.newVariantFromDefaults(ctx, p, &productdto.CreateVariantReq{
			ProductID: p.ID, SKUCode: code,
			SKULines: []productdto.SKULineReq{{SKUCode: code, Qty: 1}},
		})
		if verr != nil {
			return nil, verr
		}
		if code2, ok := s.uniqueSKUCodeIfTaken(ctx, p.ID, code, skus); ok {
			v.SKUCode = code2
		}
		v.OptionValues = opts
		skus[v.SKUCode] = true
		seen[optionKey(decodeOptionPairs(opts))] = true
		created = append(created, v)
	}
	// 若已成功合成或补齐真实变体，把新建商品时附带的空构成占位默认变体自动停用，以免阻塞上架校验。
	if len(created) > 0 || len(updated) > 0 {
		for _, v := range existing {
			if v == nil || !v.Enabled || updatedSet[v.ID] {
				continue
			}
			if len(productmodel.DecodeSKULines(v.SKULines)) == 0 && len(decodeOptionPairs(v.OptionValues)) == 0 {
				v.Enabled = false
				updated = append(updated, v)
				updatedSet[v.ID] = true
			}
		}
	}
	res := &productdto.SaveVariantListResp{ProductID: p.ID, Created: len(created)}
	if len(created) > 0 || len(updated) > 0 {
		if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
			if serr := s.productWriteScopeTx(ctx, tx, pid); serr != nil {
				return serr
			}
			if xerr := s.m.SaveVariantsTx(tx, updated, created); xerr != nil {
				return xerr
			}
			return s.enqueueProductInvalidationTx(ctx, tx, pid, p.ID)
		}); err != nil {
			return nil, err
		}
	}
	after, aerr := s.m.ListVariants(ctx, p.ID)
	if aerr != nil {
		return nil, aerr
	}
	for _, v := range after {
		res.Variants = append(res.Variants, toVariantResp(v))
	}
	return res, nil
}

func (s *Service) uniqueSKUCodeIfTaken(ctx context.Context, productID, code string, taken map[string]bool) (string, bool) {
	if !taken[code] {
		return code, false
	}
	next, err := s.uniqueSKUCode(ctx, productID, code, taken)
	if err != nil {
		return code, false
	}
	return next, true
}
