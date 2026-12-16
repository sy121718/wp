package mailservice

import (
	"context"
	"testing"
	"time"

	mailmodel "go_wp/internal/module/mail/model"
)

// TestEvalSegmentTreeOnContact 校验自动化 filter 与分群共用的条件树在单联系人上的求值。
func TestEvalSegmentTreeOnContact(t *testing.T) {
	s := NewService(nil, "", testRenderer)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	old := nowFunc
	nowFunc = func() time.Time { return now }
	t.Cleanup(func() { nowFunc = old })

	last := now.AddDate(0, 0, -5)
	contact := &mailmodel.MailContactEntity{
		ID: 1, Status: mailmodel.ContactStatusSubscribed, Source: mailmodel.ContactSourceImport,
		Tags:           mailmodel.StringArray{"vip", "华南"},
		Attributes:     mailmodel.JSONMap{"country": "CN", "order_count": 3, "order_status": "paid", "total_spent": "299.5"},
		LastActivityAt: &last,
	}
	ctx := context.Background()
	cases := []struct {
		name string
		tree map[string]any
		want bool
	}{
		{"status eq", map[string]any{"field": "status", "cmp": "eq", "value": "subscribed"}, true},
		{"status in", map[string]any{"field": "status", "cmp": "in", "value": []any{"subscribed", "pending"}}, true},
		{"source ne", map[string]any{"field": "source", "cmp": "ne", "value": "manual"}, true},
		{"tags contains", map[string]any{"field": "tags", "cmp": "contains", "value": "vip"}, true},
		{"tags not_contains", map[string]any{"field": "tags", "cmp": "not_contains", "value": "svip"}, true},
		{"attr eq", map[string]any{"field": "attr.country", "cmp": "eq", "value": "CN"}, true},
		{"attr ne", map[string]any{"field": "attr.country", "cmp": "ne", "value": "US"}, true},
		{"attr order_count gte true", map[string]any{"field": "attr.order_count", "cmp": "gte", "value": 3}, true},
		{"attr order_count gt false", map[string]any{"field": "attr.order_count", "cmp": "gt", "value": 3}, false},
		{"attr total_spent gte string float", map[string]any{"field": "attr.total_spent", "cmp": "gte", "value": "200"}, true},
		{"attr order_status eq", map[string]any{"field": "attr.order_status", "cmp": "eq", "value": "paid"}, true},
		{"attr missing numeric false", map[string]any{"field": "attr.missing_num", "cmp": "gte", "value": 1}, false},
		{"last_activity within_days", map[string]any{"field": "last_activity_at", "cmp": "within_days", "value": 7}, true},
		{"last_activity before_days", map[string]any{"field": "last_activity_at", "cmp": "before_days", "value": 2}, true},
		{"last_activity is_set", map[string]any{"field": "last_activity_at", "cmp": "is_set"}, true},
		{"and", map[string]any{"op": "and", "children": []any{
			map[string]any{"field": "status", "cmp": "eq", "value": "subscribed"},
			map[string]any{"field": "tags", "cmp": "contains", "value": "vip"},
		}}, true},
		{"or", map[string]any{"op": "or", "children": []any{
			map[string]any{"field": "status", "cmp": "eq", "value": "bounced"},
			map[string]any{"field": "tags", "cmp": "contains", "value": "vip"},
		}}, true},
		{"not", map[string]any{"op": "not", "children": []any{
			map[string]any{"field": "status", "cmp": "eq", "value": "bounced"},
		}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.EvalSegmentTree(ctx, contact, tc.tree)
			if err != nil {
				t.Fatalf("求值失败: %v", err)
			}
			if got != tc.want {
				t.Fatalf("want %v got %v", tc.want, got)
			}
		})
	}
}

// TestEvalSegmentTreeRejectsInvalid 条件树非法时沿用同一套业务错误。
func TestEvalSegmentTreeRejectsInvalid(t *testing.T) {
	s := NewService(nil, "", testRenderer)
	contact := &mailmodel.MailContactEntity{ID: 1}
	bad := map[string]any{"field": "user.password", "cmp": "eq", "value": "x"}
	if _, err := s.EvalSegmentTree(context.Background(), contact, bad); err == nil {
		t.Fatal("白名单外字段应被拒绝")
	} else if !IsSegmentConditionInvalid(err) {
		t.Fatalf("应返回分群条件业务错误，实际 %v", err)
	}
}
