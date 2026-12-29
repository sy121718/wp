package productservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/builder/richdoc"
	"go_wp/pkg/editlog"
	json "go_wp/pkg/jsonx"
)

// descriptionBinding 同时给出展示模式与保留的画布，富文本模式不向构建器暴露区块。
func descriptionBinding(raw json.RawMessage) (mode, id string) {
	var value struct {
		Mode    string `json:"mode"`
		BlockID string `json:"visualBlockId"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return "rich", ""
	}
	blockID, err := uuid.Parse(value.BlockID)
	if err != nil || blockID == uuid.Nil || blockID.String() != value.BlockID {
		return "rich", ""
	}
	if value.Mode == "visual" {
		return "visual", value.BlockID
	}
	return "rich", value.BlockID
}

// descriptionFields 兼容早期纯字符串正文。保留对象中的扩展字段及数值精度。
func descriptionFields(raw json.RawMessage) (map[string]json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if len(raw) == 0 || string(raw) == "null" {
		return fields, nil
	}
	if err := json.Unmarshal(raw, &fields); err == nil && fields != nil {
		return fields, nil
	}
	var html string
	if json.Unmarshal(raw, &html) != nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	return map[string]json.RawMessage{"html": raw}, nil
}

// mergeProductDescription 普通保存和开放接口只能改正文，区块关联只由模式切换动作写入。
func mergeProductDescription(locked, input json.RawMessage) (json.RawMessage, error) {
	if len(input) == 0 {
		return json.Or(locked, "{}"), nil
	}
	patch, err := descriptionFields(input)
	if err != nil {
		return nil, err
	}
	for key := range patch {
		if strings.EqualFold(key, "mode") || strings.EqualFold(key, "visualBlockId") {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
	}
	if len(locked) == 0 {
		return json.Marshal(patch)
	}
	fields, err := descriptionFields(locked)
	if err != nil {
		return nil, err
	}
	for key, value := range patch {
		fields[key] = value
	}
	return json.Marshal(fields)
}

func (s *Service) OpenVisualDescription(ctx context.Context, req *productdto.DescriptionModeReq, operator string) (*productdto.VisualDescriptionResp, error) {
	return s.switchDescription(ctx, req, "visual", operator)
}

func (s *Service) RestoreRichDescription(ctx context.Context, req *productdto.DescriptionModeReq, operator string) error {
	_, err := s.switchDescription(ctx, req, "rich", operator)
	return err
}

// switchDescription 锁的顺序与普通商品更新一致。区块服务用事务上下文复用同一个工程连接，
// 创建、关联、失效与审计任一步失败都一起回滚。重复打开只读已有画布，不用富文本覆盖画布。
func (s *Service) switchDescription(ctx context.Context, req *productdto.DescriptionModeReq, mode, operator string) (*productdto.VisualDescriptionResp, error) {
	if req == nil || req.ProjectID == "" || req.ID == "" || mode == "visual" && s.blocks == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	result := &productdto.VisualDescriptionResp{ProjectID: projectID, ID: req.ID, SiteID: req.SiteID}
	err = s.m.ProjectTransaction(ctx, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if err := s.productWriteScopeTx(txCtx, tx, projectID); err != nil {
			return err
		}
		p, err := s.m.GetForUpdateTx(txCtx, tx, req.ID, projectID)
		if err != nil {
			return mapNotFound(err)
		}
		prev, blockID := descriptionBinding(p.Description)
		if mode == "visual" {
			result.BlockID, err = s.descriptionBlock(txCtx, p, blockID)
			if err != nil {
				return err
			}
		} else {
			result.BlockID = blockID
		}
		if prev == mode {
			return nil
		}
		fields, err := descriptionFields(p.Description)
		if err != nil {
			return err
		}
		if _, ok := fields["html"]; !ok {
			fields["html"] = json.RawMessage(`""`)
		}
		for key, value := range map[string]string{"mode": mode, "visualBlockId": result.BlockID} {
			fields[key], err = json.Marshal(value)
			if err != nil {
				return err
			}
		}
		p.Description, err = json.Marshal(fields)
		if err != nil {
			return err
		}
		p.UpdatedAt = time.Now().UTC()
		if err = s.m.PatchDescriptionTx(txCtx, tx, p); err != nil {
			return mapNotFound(err)
		}
		if err = s.enqueueProductInvalidationTx(txCtx, tx, projectID, p.ID); err != nil {
			return err
		}
		field := editlog.Summary("descriptionMode", prev, mode)
		edits := productEdits{p.ID: editlog.NewEntry(txCtx, "update", "", []editlog.Field{field})}
		if err := s.m.AppendEditsTx(txCtx, tx, projectID, edits); err != nil {
			return err
		}
		before := masterdatacontract.NewSnapshot("description_mode", prev, "description_block_id", blockID)
		after := masterdatacontract.NewSnapshot("description_mode", mode, "description_block_id", result.BlockID)
		return s.recordChangesTx(txCtx, tx, productChangeInput(p, masterdataenums.ActionUpdate, masterdataenums.OriginProduct, operator, before, after))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) descriptionBlock(ctx context.Context, p *productmodel.ProductEntity, blockID string) (string, error) {
	var block *blockcontract.BlockResp
	var err error
	if blockID != "" {
		block, err = s.blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: p.ProjectID, ID: blockID})
	} else {
		doc, buildErr := richdoc.BuildVisualBodyDocument(descriptionHTML(p.Description))
		if buildErr != nil {
			return "", buildErr
		}
		name := []rune(p.Name)
		// 同名商品可以共存，保留完整的商品 ID 以免区块名称冲突。
		block, err = s.blocks.Create(ctx, &blockcontract.CreateReq{
			ProjectID: p.ProjectID, Document: doc, Name: string(name[:min(55, len(name))]) + " · " + p.ID,
		})
	}
	if err != nil {
		return "", err
	}
	if block == nil || block.ProjectID != p.ProjectID || blockID != "" && block.ID != blockID {
		return "", blockcontract.ErrNotFound
	}
	id, err := uuid.Parse(block.ID)
	if err != nil || id == uuid.Nil {
		return "", blockcontract.ErrNotFound
	}
	return id.String(), nil
}

// ListBlockSourceRefs 删除或更改复用方式前，即使已经切回富文本也要保护之前保存的画布。
func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
	id, err := uuid.Parse(strings.TrimSpace(blockID))
	if err != nil || id == uuid.Nil {
		return nil, nil
	}
	projects, err := s.crossProjectRefScope(ctx)
	if err != nil {
		return nil, err
	}
	var refs []blockcontract.BlockUsage
	for _, projectID := range projects {
		rows, err := s.m.ListDescriptionBlockRefs(ctx, projectID, id.String())
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			refs = append(refs, blockcontract.BlockUsage{Kind: blockcontract.UsageKindProductDescription, ProjectID: projectID, EntityID: p.ID, Label: p.Name})
		}
	}
	return refs, nil
}
