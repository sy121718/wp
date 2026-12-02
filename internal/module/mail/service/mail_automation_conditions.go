package mailservice

import (
	"context"
	"errors"
	"fmt"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"strings"
	"time"
)

type Condition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

const (
	condOpEq     = "eq"
	condOpNeq    = "neq"
	condOpHas    = "has"
	condOpNotHas = "not_has"
	condOpGt     = "gt"
	condOpGte    = "gte"
	condOpLt     = "lt"
	condOpLte    = "lte"
)

func (s *Service) evalConditions(ctx context.Context, contact *mailmodel.MailContactEntity, params map[string]any) (bool, error) {
	// 条件树优先：与分群共用同一套条件模型（白名单 + 结构 + 深度/节点上限），
	// 旧 conditions 仅作兼容形态保留给尚未迁移的自动化定义。
	if tree, ok := params["tree"].(map[string]any); ok && len(tree) > 0 {
		return s.EvalSegmentTree(ctx, contact, tree)
	}
	raw, _ := params["conditions"].([]any)
	if len(raw) == 0 {
		return false, errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondMissing, nil))
	}
	anyMode := strings.TrimSpace(toString(params["mode"])) == ConditionModeAny

	seen := 0
	for _, item := range raw {
		ok, err := s.evalOneCondition(ctx, contact, item)
		if err != nil {
			return false, err
		}
		if ok {
			seen++
		}

		if anyMode && ok {
			return true, nil
		}
		if !anyMode && !ok {
			return false, nil
		}
	}
	if seen == 0 && !anyMode {
		return false, nil
	}
	return !anyMode || seen > 0, nil
}

func (s *Service) evalOneCondition(ctx context.Context, contact *mailmodel.MailContactEntity, item any) (bool, error) {
	switch v := item.(type) {
	case string:
		return s.evalPrefixCondition(ctx, contact, strings.TrimSpace(v))
	case map[string]any:
		return s.evalStructuredCondition(ctx, contact, v)
	}
	return false, errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondUnknown,
		map[string]string{mailenums.RunArgCondition: fmt.Sprintf("%v", item)}))
}

func (s *Service) evalPrefixCondition(ctx context.Context, contact *mailmodel.MailContactEntity, cond string) (bool, error) {
	switch {
	case cond == "":

		return false, nil
	case cond == "opened":
		return s.m.ContactHasEvent(ctx, contact.ID, mailmodel.EventTypeOpen)
	case cond == "clicked":
		return s.m.ContactHasEvent(ctx, contact.ID, mailmodel.EventTypeClick)
	case cond == "subscribed":
		return contact.Status == mailmodel.ContactStatusSubscribed, nil
	case strings.HasPrefix(cond, "has_tag:"):
		tag := strings.TrimSpace(strings.TrimPrefix(cond, "has_tag:"))
		if tag == "" {
			return false, errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondTagMissing, nil))
		}
		tags, err := s.m.GetContactTags(ctx, contact.ID)
		if err != nil {
			return false, err
		}
		for _, t := range tags {
			if t == tag {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondUnknown,
			map[string]string{mailenums.RunArgCondition: cond}))
	}
}

func (s *Service) evalStructuredCondition(ctx context.Context, contact *mailmodel.MailContactEntity, raw map[string]any) (bool, error) {
	var cond Condition
	cond.Field = strings.TrimSpace(toString(raw["field"]))
	cond.Op = strings.TrimSpace(toString(raw["op"]))
	cond.Value = raw["value"]
	if cond.Field == "" || cond.Op == "" {
		return false, conditionErr(cond, "field 与 op 都必须填")
	}

	switch cond.Field {
	case "status":
		return compareString(string(contact.Status), cond)
	case "email":
		return compareString(contact.Email, cond)
	case "name":
		name := ""
		if contact.Name != nil {
			name = *contact.Name
		}
		return compareString(name, cond)
	case "source":
		return compareString(contact.Source, cond)
	case "last_activity_at":
		if contact.LastActivityAt == nil {

			return false, nil
		}
		return compareTime(*contact.LastActivityAt, cond)
	case "tags":
		tags, err := s.m.GetContactTags(ctx, contact.ID)
		if err != nil {
			return false, err
		}
		return compareTags(tags, cond)
	default:
		return false, conditionErr(cond, "未知字段")
	}
}

func conditionErr(cond Condition, reason string) error {
	return errors.New(mailenums.EncodeRunText(mailenums.RunKeyCondInvalid, map[string]string{
		mailenums.RunArgCondition: fmt.Sprintf("%s %s %v（%s）", cond.Field, cond.Op, cond.Value, reason),
	}))
}

func compareString(actual string, cond Condition) (bool, error) {
	want := strings.TrimSpace(toString(cond.Value))
	switch cond.Op {
	case condOpEq:
		return actual == want, nil
	case condOpNeq:
		return actual != want, nil
	}
	return false, conditionErr(cond, "该字段只支持 eq / neq")
}

func compareTime(actual time.Time, cond Condition) (bool, error) {
	var want time.Time
	text := strings.TrimSpace(toString(cond.Value))
	if days, ok := toInt(cond.Value); ok {
		want = time.Now().Add(time.Duration(days) * 24 * time.Hour)
	} else {
		parsed, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return false, conditionErr(cond, "时间要填 RFC3339 或天数")
		}
		want = parsed
	}
	switch cond.Op {
	case condOpGt:
		return actual.After(want), nil
	case condOpGte:
		return actual.After(want) || actual.Equal(want), nil
	case condOpLt:
		return actual.Before(want), nil
	case condOpLte:
		return actual.Before(want) || actual.Equal(want), nil
	}
	return false, conditionErr(cond, "时间字段只支持 gt / gte / lt / lte")
}

func compareTags(tags []string, cond Condition) (bool, error) {
	want := strings.TrimSpace(toString(cond.Value))
	if want == "" {
		return false, conditionErr(cond, "标签名不能为空")
	}
	found := false
	for _, t := range tags {
		if t == want {
			found = true
			break
		}
	}
	switch cond.Op {
	case condOpHas:
		return found, nil
	case condOpNotHas:
		return !found, nil
	}
	return false, conditionErr(cond, "标签字段只支持 has / not_has")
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
