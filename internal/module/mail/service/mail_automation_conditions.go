package mailservice

import (
	"context"
	"errors"
	"strings"

	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
)

// 条件已统一为条件树（见 mail_segment_eval.go 的 EvalSegmentTree）。
// 旧的扁平 conditions / 结构化 Condition 与对应比较函数均已删除，不留双轨。

// evalConditions 对 filter 节点求值：只认 params.tree（与分群共用同一套条件模型）。
func (s *Service) evalConditions(ctx context.Context, contact *mailmodel.MailContactEntity, params map[string]any) (bool, error) {
	tree, ok := params["tree"].(map[string]any)
	if !ok || len(tree) == 0 {
		return false, errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondMissing, nil))
	}
	return s.EvalSegmentTree(ctx, contact, tree)
}

func tagListText(tags []string) string {
	if len(tags) == 0 {
		return "—"
	}
	return strings.Join(tags, ", ")
}

func refreshContact(ctx context.Context, s *Service, c *mailmodel.MailContactEntity) *mailmodel.MailContactEntity {
	row, err := s.m.GetContact(ctx, c.ID)
	if err != nil {
		return c
	}
	return row
}
