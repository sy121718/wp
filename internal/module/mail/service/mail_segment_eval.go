package mailservice

import (
	"context"
	"strings"
	"time"

	mailmodel "go_wp/internal/module/mail/model"
)

// timeNow 是包内时钟入口。
func timeNow() time.Time { return time.Now() }

// EvalSegmentTree 对单个联系人求值同一套条件树（与分群编译器共用白名单与结构）。
// 用于自动化 filter 节点：同一个条件模型既能在库里筛人（SQL 编译），也能在单联系人上判定。
func (s *Service) EvalSegmentTree(ctx context.Context, contact *mailmodel.MailContactEntity, rawMap map[string]any) (bool, error) {
	// 与 CompileSegmentCondition 保持一致：空条件树表示匹配全部联系人。
	if len(rawMap) == 0 {
		return true, nil
	}
	node, err := parseSegmentNode(rawMap, 1, new(int))
	if err != nil {
		return false, err
	}
	return s.evalSegmentNode(ctx, contact, node)
}

func (s *Service) evalSegmentNode(ctx context.Context, c *mailmodel.MailContactEntity, n *segmentNode) (bool, error) {
	if n == nil {
		return true, nil
	}
	switch n.Op {
	case "":
		return s.evalSegmentLeaf(ctx, c, n)
	case "not":
		ok, err := s.evalSegmentNode(ctx, c, n.Children[0])
		return !ok, err
	case "and":
		for _, ch := range n.Children {
			ok, err := s.evalSegmentNode(ctx, c, ch)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case "or":
		for _, ch := range n.Children {
			ok, err := s.evalSegmentNode(ctx, c, ch)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	}
	return false, conditionInvalid("未知的分组操作符")
}

func (s *Service) evalSegmentLeaf(ctx context.Context, c *mailmodel.MailContactEntity, n *segmentNode) (bool, error) {
	switch {
	case n.Field == "status":
		return evalStrIn(c.Status, n), nil
	case n.Field == "source":
		return evalStrIn(c.Source, n), nil
	case n.Field == "tags":
		has := false
		for _, t := range c.Tags {
			if t == toString(n.Value) {
				has = true
				break
			}
		}
		if n.Cmp == "not_contains" {
			return !has, nil
		}
		return has, nil
	case n.Field == "list":
		ids := uintSlice(n.Value)
		if len(ids) == 0 {
			return false, nil
		}
		members, err := s.m.ListMembershipsOfContact(ctx, c.ID, ids)
		if err != nil {
			return false, err
		}
		in := false
		for _, m := range members {
			if m.Status == mailmodel.ListMemberStatusActive {
				in = true
			}
		}
		if n.Cmp == "not_in" {
			return !in, nil
		}
		return in, nil
	case n.Field == "subscribed_at" || n.Field == "last_activity_at":
		t := c.SubscribedAt
		if n.Field == "last_activity_at" {
			t = c.LastActivityAt
		}
		if n.Cmp == "is_set" {
			return t != nil, nil
		}
		if n.Cmp == "is_not_set" {
			return t == nil, nil
		}
		days, _ := toInt(n.Value)
		if t == nil {
			return false, nil
		}
		cutoff := nowFunc().AddDate(0, 0, -days)
		if n.Cmp == "within_days" {
			return !t.Before(cutoff), nil
		}
		return t.Before(cutoff), nil
	case strings.HasPrefix(n.Field, "attr."):
		key := strings.TrimPrefix(n.Field, "attr.")
		var rawVal any
		val := ""
		if c.Attributes != nil {
			if v, ok := c.Attributes[key]; ok {
				rawVal = v
				val = strings.TrimSpace(toString(v))
			}
		}
		switch n.Cmp {
		case "eq":
			return val == toString(n.Value), nil
		case "ne":
			return val != toString(n.Value), nil
		case "in", "not_in":
			hit := false
			for _, want := range strSlice(n.Value) {
				if val == want {
					hit = true
					break
				}
			}
			if n.Cmp == "not_in" {
				return !hit, nil
			}
			return hit, nil
		case "contains":
			// 与 SQL 侧 attributes -> ? @> ?::jsonb 保持语义一致：数组按元素精确包含，标量按相等匹配。
			want := toString(n.Value)
			switch arr := rawVal.(type) {
			case []any:
				for _, item := range arr {
					if toString(item) == want {
						return true, nil
					}
				}
				return false, nil
			case []string:
				for _, item := range arr {
					if item == want {
						return true, nil
					}
				}
				return false, nil
			default:
				return val == want, nil
			}
		case "gt", "gte", "lt", "lte":
			actual, aok := toFloat(rawVal)
			want, wok := toFloat(n.Value)
			if !aok || !wok {
				return false, nil
			}
			switch n.Cmp {
			case "gt":
				return actual > want, nil
			case "gte":
				return actual >= want, nil
			case "lt":
				return actual < want, nil
			case "lte":
				return actual <= want, nil
			}
		}
	case n.Field == "event.sent" || n.Field == "event.delivered":
		kind := strings.TrimPrefix(n.Field, "event.")
		m, _ := n.Value.(map[string]any)
		days, _ := toInt(m["days"])
		min, _ := toInt(m["min"])
		count, err := s.m.CountContactLogsSince(ctx, c.ID, kind, nowFunc().AddDate(0, 0, -days))
		if err != nil {
			return false, err
		}
		return int(count) >= min, nil
	case isSegmentEventField(n.Field):
		eventType := strings.TrimPrefix(n.Field, "event.")
		m, _ := n.Value.(map[string]any)
		days, _ := toInt(m["days"])
		min, _ := toInt(m["min"])
		count, err := s.m.CountContactEventsSince(ctx, c.ID, eventType, nowFunc().AddDate(0, 0, -days))
		if err != nil {
			return false, err
		}
		return int(count) >= min, nil
	}
	return false, conditionInvalid("无法求值该条件")
}

func evalStrIn(actual string, n *segmentNode) bool {
	if n.Cmp == "in" || n.Cmp == "not_in" {
		hit := false
		for _, v := range strSlice(n.Value) {
			if actual == v {
				hit = true
				break
			}
		}
		if n.Cmp == "not_in" {
			return !hit
		}
		return hit
	}
	want := toString(n.Value)
	if n.Cmp == "ne" {
		return actual != want
	}
	return actual == want
}

// nowFunc 便于测试注入固定时钟。
var nowFunc = timeNow
