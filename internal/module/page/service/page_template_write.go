package pageservice

import (
	"context"

	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

// SetTemplateExistencePort 注入模板存在性复核端口。
//
// 页面文档新增结构模板绑定时，写事务必须持工程内容写锁并确认这些模板仍存在；
// 端口缺失时只要文档引用了结构模板就拒绝写入（fail-closed）。
func (s *Service) SetTemplateExistencePort(port contenttemplatecontract.TemplateExistenceTxReader) {
	s.templateCheck = port
}

// templateIDsInPageDocument 返回页面文档 settings.structure 里绑定的模板 id。
func templateIDsInPageDocument(doc json.RawMessage) []string {
	if len(doc) == 0 {
		return nil
	}
	bindings, err := pipeline.ParseStructureBindings(doc)
	if err != nil {
		return nil
	}
	return builderTemplateIDs(bindings)
}

func builderTemplateIDs(bindings builder.StructureBindings) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(bindings.SlotTemplates)+2)
	for _, id := range bindings.TemplateBindings() {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// lockAndCheckPageTemplateRefsTx 在写事务内先取工程内容写锁，再确认文档引用的
// 结构模板仍存在：引用新增与模板删除共用同一把锁，删除提交后写者不会写出悬空引用。
func (s *Service) lockAndCheckPageTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, doc json.RawMessage) error {
	ids := templateIDsInPageDocument(doc)
	hasBlocks := false
	if len(doc) > 0 {
		if parsed, perr := builder.ParsePage(doc); perr == nil && parsed != nil {
			hasBlocks = len(builder.ReferencedBlockIDs(parsed.Root)) > 0
		}
	}
	if len(ids) == 0 && !hasBlocks {
		return nil
	}
	if err := rls.LockProjectContentWrite(ctx, tx, projectID); err != nil {
		return err
	}
	return s.checkPageTemplateRefsTx(ctx, tx, projectID, ids)
}

func (s *Service) checkPageTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if s.templateCheck == nil {
		return contenttemplatecontract.ErrTemplateGone()
	}
	missing, err := s.templateCheck.MissingTemplateIDsTx(ctx, tx, projectID, ids)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return contenttemplatecontract.ErrTemplateGone()
	}
	return nil
}

// pageDocWithActiveThemeForCheck 把目标站点的结构绑定并进临时文档仅用于引用复核，
// 不回写草稿：写入阶段仍 fail-closed，避免站点外观绑定了缺失/跨工程模板却先落库。
func (s *Service) pageDocWithActiveThemeForCheck(ctx context.Context, projectID, siteID string, doc json.RawMessage) (json.RawMessage, error) {
	if s == nil || s.project == nil {
		return doc, nil
	}
	merged, err := s.mergeAppearanceForSite(ctx, projectID, siteID, doc)
	if err != nil {
		return nil, err
	}
	if len(merged) == 0 {
		return doc, nil
	}
	return merged, nil
}
