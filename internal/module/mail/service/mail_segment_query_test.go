package mailservice

import (
	"strings"
	"testing"
)

// TestCompileSegmentConditionValid 覆盖白名单字段与操作符的正确编译。
func TestCompileSegmentConditionValid(t *testing.T) {
	cases := map[string]struct {
		json     string
		wantSQL  string
		wantArgN int
	}{
		"status eq":         {`{"field":"status","cmp":"eq","value":"subscribed"}`, "status = ?", 1},
		"status in":         {`{"field":"status","cmp":"in","value":["subscribed","pending"]}`, "status IN (?)", 1},
		"source ne":         {`{"field":"source","cmp":"ne","value":"import"}`, "source <> ?", 1},
		"tags contains":     {`{"field":"tags","cmp":"contains","value":"vip"}`, "tags @> ?::text[]", 1},
		"tags not":          {`{"field":"tags","cmp":"not_contains","value":"vip"}`, "NOT (COALESCE(tags, '{}'::text[]) @> ?::text[])", 1},
		"list in":           {`{"field":"list","cmp":"in","value":[1,2]}`, "id IN (SELECT contact_id FROM mail_list_members", 1},
		"list not_in":       {`{"field":"list","cmp":"not_in","value":[3]}`, "id NOT IN (SELECT contact_id FROM mail_list_members", 1},
		"subscribed within": {`{"field":"subscribed_at","cmp":"within_days","value":30}`, "subscribed_at >= now()", 1},
		"last before":       {`{"field":"last_activity_at","cmp":"before_days","value":90}`, "last_activity_at < now()", 1},
		"last is_set":       {`{"field":"last_activity_at","cmp":"is_set"}`, "last_activity_at IS NOT NULL", 0},
		"last is_not_set":   {`{"field":"last_activity_at","cmp":"is_not_set"}`, "last_activity_at IS NULL", 0},
		"attr eq":           {`{"field":"attr.country","cmp":"eq","value":"CN"}`, "attributes ->> ? = ?", 2},
		"attr in":           {`{"field":"attr.country","cmp":"in","value":["CN","US"]}`, "attributes ->> ? IN (?)", 2},
		"attr contains":     {`{"field":"attr.tags","cmp":"contains","value":"x"}`, "attributes -> ? @> ?::jsonb", 2},
		"attr ne":           {`{"field":"attr.country","cmp":"ne","value":"US"}`, "COALESCE(attributes ->> ?, '') <> ?", 2},
		"event open min 0":  {`{"field":"event.open","cmp":"within_days_count","value":{"days":30,"min":0}}`, "TRUE", 0},
		"event sent min 0":  {`{"field":"event.sent","cmp":"within_days_count","value":{"days":30,"min":0}}`, "TRUE", 0},
		"event open":        {`{"field":"event.open","cmp":"within_days_count","value":{"days":30,"min":1}}`, "id IN (SELECT contact_id FROM mail_campaign_events", 3},
		"event click":       {`{"field":"event.click","cmp":"within_days_count","value":{"days":7,"min":2}}`, "event_type = ?", 3},
		"and two":           {`{"op":"and","children":[{"field":"status","cmp":"eq","value":"subscribed"},{"field":"tags","cmp":"contains","value":"vip"}]}`, " AND ", 2},
		"or two":            {`{"op":"or","children":[{"field":"status","cmp":"eq","value":"subscribed"},{"field":"source","cmp":"eq","value":"import"}]}`, " OR ", 2},
		"not":               {`{"op":"not","children":[{"field":"status","cmp":"eq","value":"bounced"}]}`, "NOT (", 1},
		"nested or in and":  {`{"op":"and","children":[{"field":"status","cmp":"eq","value":"subscribed"},{"op":"or","children":[{"field":"source","cmp":"eq","value":"import"},{"field":"source","cmp":"eq","value":"manual"}]}]}`, " AND ", 3},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cond, err := CompileSegmentCondition([]byte(tc.json))
			if err != nil {
				t.Fatalf("应编译成功: %v", err)
			}
			if !strings.Contains(cond.SQL, tc.wantSQL) {
				t.Fatalf("SQL 缺少 %q，实际 %q", tc.wantSQL, cond.SQL)
			}
			if len(cond.Args) != tc.wantArgN {
				t.Fatalf("参数数量应 %d，实际 %d（args=%v）", tc.wantArgN, len(cond.Args), cond.Args)
			}
		})
	}
}

// TestCompileSegmentConditionRejects 覆盖注入尝试与越界：恶意字段、超深树、超长值、未知操作符。
func TestCompileSegmentConditionRejects(t *testing.T) {
	deep := `{"op":"and","children":[{"op":"and","children":[{"op":"and","children":[{"op":"and","children":[{"op":"and","children":[{"field":"status","cmp":"eq","value":"x"}]}]}]}]}]}`
	many := `{"op":"and","children":[` + strings.Repeat(`{"field":"status","cmp":"eq","value":"x"},`, 60) + `{"field":"status","cmp":"eq","value":"x"}]}`
	cases := map[string]string{
		"恶意字段名":   `{"field":"status; DROP TABLE mail_contacts;--","cmp":"eq","value":"x"}`,
		"未知名空间":   `{"field":"user.password","cmp":"eq","value":"x"}`,
		"事件回复未开放": `{"field":"event.reply","cmp":"eq","value":"x"}`,
		"不支持的属性键": `{"field":"attr.a-b","cmp":"eq","value":"x"}`,
		"属性键过长":   `{"field":"attr.` + strings.Repeat("a", 41) + `","cmp":"eq","value":"x"}`,
		"值过长":     `{"field":"status","cmp":"eq","value":"` + strings.Repeat("a", 201) + `"}`,
		"非法操作符":   `{"field":"status","cmp":"like","value":"x"}`,
		"空值":      `{"field":"status","cmp":"eq","value":""}`,
		"in 非数组":  `{"field":"status","cmp":"in","value":"x"}`,
		"空数组":     `{"field":"status","cmp":"in","value":[]}`,
		"深树":      deep,
		"节点过多":    many,
		"not 多子":  `{"op":"not","children":[{"field":"status","cmp":"eq","value":"x"},{"field":"status","cmp":"eq","value":"y"}]}`,
		"未知分组":    `{"op":"xor","children":[{"field":"status","cmp":"eq","value":"x"}]}`,
		"空分组":     `{"op":"and","children":[]}`,
		"非对象子条件":  `{"op":"and","children":["x"]}`,
		"天数越界":    `{"field":"subscribed_at","cmp":"within_days","value":99999}`,
		"事件次数越界":  `{"field":"event.open","cmp":"within_days_count","value":{"days":30,"min":999999}}`,
		"非法JSON":  `{not json`,
		"叶子缺字段":   `{"cmp":"eq","value":"x"}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := CompileSegmentCondition([]byte(raw)); err == nil {
				t.Fatalf("应拒绝：%s", raw)
			} else if !IsSegmentConditionInvalid(err) {
				t.Fatalf("应返回分群条件业务错误，实际 %v", err)
			}
		})
	}
}

func TestCompileSegmentConditionEmpty(t *testing.T) {
	for _, raw := range []string{"", "{}", "null"} {
		cond, err := CompileSegmentCondition([]byte(raw))
		if err != nil {
			t.Fatalf("%q 应编译为空条件: %v", raw, err)
		}
		if cond.SQL != "" {
			t.Fatalf("%q 空条件 SQL 应为空，实际 %q", raw, cond.SQL)
		}
	}
}

func TestCompileSegmentSystemBehaviorAndNumericAttr(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"event.sent", `{"field":"event.sent","cmp":"within_days_count","value":{"days":30,"min":1}}`, "mail_logs"},
		{"event.delivered", `{"field":"event.delivered","cmp":"within_days_count","value":{"days":14,"min":2}}`, "status = 'delivered'"},
		{"event.bounce", `{"field":"event.bounce","cmp":"within_days_count","value":{"days":7,"min":1}}`, "mail_campaign_events"},
		{"event.unsubscribe", `{"field":"event.unsubscribe","cmp":"within_days_count","value":{"days":30,"min":1}}`, "mail_campaign_events"},
		{"attr.order_count gte", `{"field":"attr.order_count","cmp":"gte","value":3}`, "::numeric >="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cond, err := CompileSegmentCondition([]byte(tc.raw))
			if err != nil {
				t.Fatalf("编译失败: %v", err)
			}
			if !strings.Contains(cond.SQL, tc.want) {
				t.Fatalf("SQL 缺少 %q，实际 %q", tc.want, cond.SQL)
			}
		})
	}
	if _, err := CompileSegmentCondition([]byte(`{"field":"attr.order_count","cmp":"gte","value":"not-a-num"}`)); err == nil {
		t.Fatal("非数字的数值比较应被拒绝")
	}
}
