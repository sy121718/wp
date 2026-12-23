package mailservice

import (
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strconv"
	"strings"

	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
)

// 条件树编译：把白名单条件编译成参数化 SQL 片段（只产出条件与参数，由 model 执行）。
// 设计见 docs/mail-segment-condition-tree-design.md。

const (
	segmentMaxDepth    = 5
	segmentMaxNodes    = 50
	segmentMaxValueLen = 200
)

var attrKeyRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,39}$`)

// SegmentCondition 是编译结果：SQL 条件片段 + 参数。字段名来自白名单常量，值一律参数化。
type SegmentCondition struct {
	SQL  string
	Args []any
}

// 条件树节点（解析后的中间表示）。
type segmentNode struct {
	Op       string // and / or / not
	Children []*segmentNode
	Field    string
	Cmp      string
	Value    any
}

// CompileSegmentCondition 解析并编译条件树 JSON。空树返回空条件（= 全部联系人，由调用方声明语义）。
func CompileSegmentCondition(raw []byte) (*SegmentCondition, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return &SegmentCondition{}, nil
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, conditionInvalid("条件树不是合法 JSON")
	}
	node, err := parseSegmentNode(root, 1, new(int))
	if err != nil {
		return nil, err
	}
	return compileSegmentNode(node)
}

func parseSegmentNode(raw map[string]any, depth int, count *int) (*segmentNode, error) {
	if depth > segmentMaxDepth {
		return nil, conditionInvalid("条件树嵌套过深")
	}
	*count++
	if *count > segmentMaxNodes {
		return nil, conditionInvalid("条件树节点过多")
	}
	op := strings.ToLower(strings.TrimSpace(toString(raw["op"])))
	if op != "" {
		switch op {
		case "and", "or":
			children, ok := raw["children"].([]any)
			if !ok || len(children) == 0 {
				return nil, conditionInvalid("分组节点必须包含子条件")
			}
			node := &segmentNode{Op: op}
			for _, ch := range children {
				cm, isMap := ch.(map[string]any)
				if !isMap {
					return nil, conditionInvalid("子条件必须是对象")
				}
				cn, cerr := parseSegmentNode(cm, depth+1, count)
				if cerr != nil {
					return nil, cerr
				}
				node.Children = append(node.Children, cn)
			}
			return node, nil
		case "not":
			children, ok := raw["children"].([]any)
			if !ok || len(children) != 1 {
				return nil, conditionInvalid("not 节点必须恰好一个子条件")
			}
			cm, isMap := children[0].(map[string]any)
			if !isMap {
				return nil, conditionInvalid("子条件必须是对象")
			}
			cn, cerr := parseSegmentNode(cm, depth+1, count)
			if cerr != nil {
				return nil, cerr
			}
			return &segmentNode{Op: "not", Children: []*segmentNode{cn}}, nil
		default:
			return nil, conditionInvalid("未知的分组操作符")
		}
	}
	field := strings.TrimSpace(toString(raw["field"]))
	cmp := strings.ToLower(strings.TrimSpace(toString(raw["cmp"])))
	if field == "" || cmp == "" {
		return nil, conditionInvalid("叶子条件缺少字段或操作符")
	}
	if err := validateSegmentField(field, cmp, raw["value"]); err != nil {
		return nil, err
	}
	return &segmentNode{Field: field, Cmp: cmp, Value: raw["value"]}, nil
}

// validateSegmentField 校验字段白名单、允许操作符与值形状/长度。
func validateSegmentField(field, cmp string, value any) error {
	allowed := func(cmps ...string) error {
		for _, c := range cmps {
			if cmp == c {
				return nil
			}
		}
		return conditionInvalid("该字段不支持此操作符")
	}
	switch {
	case field == "status" || field == "source":
		if err := allowed("eq", "ne", "in", "not_in"); err != nil {
			return err
		}
		return validateSegmentValue(value, cmp == "in" || cmp == "not_in")
	case field == "tags":
		if err := allowed("contains", "not_contains"); err != nil {
			return err
		}
		return validateScalarValue(value)
	case field == "list":
		if err := allowed("in", "not_in"); err != nil {
			return err
		}
		return validateIDList(value)
	case field == "subscribed_at" || field == "last_activity_at":
		if err := allowed("before_days", "within_days", "is_set", "is_not_set"); err != nil {
			return err
		}
		if cmp == "is_set" || cmp == "is_not_set" {
			return nil
		}
		return validateDaysValue(value)
	case strings.HasPrefix(field, "attr."):
		if err := allowed("eq", "ne", "in", "not_in", "contains", "gt", "gte", "lt", "lte"); err != nil {
			return err
		}
		key := strings.TrimPrefix(field, "attr.")
		if !attrKeyRe.MatchString(key) {
			return conditionInvalid("属性键名不合法")
		}
		if cmp == "gt" || cmp == "gte" || cmp == "lt" || cmp == "lte" {
			return validateNumericValue(value)
		}
		return validateSegmentValue(value, cmp == "in" || cmp == "not_in")
	case isSegmentEventField(field):
		if err := allowed("within_days_count"); err != nil {
			return err
		}
		return validateEventValue(value)
	}
	return conditionInvalid("字段不在白名单内")
}

func isSegmentEventField(field string) bool {
	switch field {
	case "event.sent", "event.delivered", "event.open", "event.click", "event.bounce", "event.unsubscribe":
		return true
	default:
		return false
	}
}

func validateNumericValue(v any) error {
	if _, ok := toFloat(v); !ok {
		return conditionInvalid("数值比较条件必须填写合法数字")
	}
	return nil
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func validateScalarValue(v any) error {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return conditionInvalid("值必须是非空字符串")
	}
	if len(s) > segmentMaxValueLen {
		return conditionInvalid("值过长")
	}
	return nil
}

func validateSegmentValue(v any, list bool) error {
	if list {
		arr, ok := v.([]any)
		if !ok || len(arr) == 0 {
			return conditionInvalid("值必须是非空数组")
		}
		for _, item := range arr {
			if err := validateScalarValue(item); err != nil {
				return err
			}
		}
		return nil
	}
	return validateScalarValue(v)
}

// validateIDList 校验列表 ID 数组：每个元素必须是正整数。
func validateIDList(v any) error {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return conditionInvalid("列表条件值必须是非空 ID 数组")
	}
	for _, item := range arr {
		n, ok := toInt(item)
		if !ok || n <= 0 {
			return conditionInvalid("列表 ID 必须是正整数")
		}
	}
	return nil
}

func validateDaysValue(v any) error {
	days, ok := toInt(v)
	if !ok || days < 0 || days > 3650 {
		return conditionInvalid("天数必须是 0~3650 的整数")
	}
	return nil
}

func validateEventValue(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return conditionInvalid("事件条件值必须是对象")
	}
	days, dok := toInt(m["days"])
	min, mok := toInt(m["min"])
	if !dok || days < 0 || days > 3650 {
		return conditionInvalid("事件天数不合法")
	}
	if !mok || min < 0 || min > 10000 {
		return conditionInvalid("事件次数不合法")
	}
	return nil
}

// compileSegmentNode 把中间表示编译成参数化条件。
func compileSegmentNode(n *segmentNode) (*SegmentCondition, error) {
	if n == nil {
		return &SegmentCondition{}, nil
	}
	if n.Op == "" {
		return compileSegmentLeaf(n)
	}
	if n.Op == "not" {
		child, err := compileSegmentNode(n.Children[0])
		if err != nil {
			return nil, err
		}
		return &SegmentCondition{SQL: "NOT (" + child.SQL + ")", Args: child.Args}, nil
	}
	parts := make([]string, 0, len(n.Children))
	var args []any
	for _, ch := range n.Children {
		cc, err := compileSegmentNode(ch)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(cc.SQL) == "" {
			continue
		}
		parts = append(parts, "("+cc.SQL+")")
		args = append(args, cc.Args...)
	}
	if len(parts) == 0 {
		return &SegmentCondition{}, nil
	}
	joiner := " AND "
	if n.Op == "or" {
		joiner = " OR "
	}
	return &SegmentCondition{SQL: strings.Join(parts, joiner), Args: args}, nil
}

func compileSegmentLeaf(n *segmentNode) (*SegmentCondition, error) {
	field, cmp := n.Field, n.Cmp
	switch {
	case field == "status" || field == "source":
		col := field
		if cmp == "in" || cmp == "not_in" {
			arr := strSlice(n.Value)
			op := "IN"
			if cmp == "not_in" {
				op = "NOT IN"
			}
			return &SegmentCondition{SQL: col + " " + op + " (?)", Args: []any{arr}}, nil
		}
		op := "="
		if cmp == "ne" {
			op = "<>"
		}
		return &SegmentCondition{SQL: col + " " + op + " ?", Args: []any{toString(n.Value)}}, nil
	case field == "tags":
		// contains = 标签数组包含该标签（@>）；not_contains = 不包含（COALESCE 兼容 NULL 数组）。
		if cmp == "not_contains" {
			return &SegmentCondition{SQL: "NOT (COALESCE(tags, '{}'::text[]) @> ?::text[])", Args: []any{mailmodel.StringArray{toString(n.Value)}}}, nil
		}
		return &SegmentCondition{SQL: "tags @> ?::text[]", Args: []any{mailmodel.StringArray{toString(n.Value)}}}, nil
	case field == "list":
		arr := uintSlice(n.Value)
		op := "IN"
		if cmp == "not_in" {
			op = "NOT IN"
		}
		return &SegmentCondition{
			SQL:  "id " + op + " (SELECT contact_id FROM mail_list_members WHERE list_id IN (?) AND status = 'active')",
			Args: []any{arr},
		}, nil
	case field == "subscribed_at" || field == "last_activity_at":
		return compileTimeLeaf(field, cmp, n.Value)
	case strings.HasPrefix(field, "attr."):
		key := strings.TrimPrefix(field, "attr.")
		switch cmp {
		case "eq", "ne":
			if cmp == "ne" {
				// 与 EvalSegmentTree 一致：缺失属性视为空串，NULL <> 'x' 应命中。
				return &SegmentCondition{SQL: "COALESCE(attributes ->> ?, '') <> ?", Args: []any{key, toString(n.Value)}}, nil
			}
			return &SegmentCondition{SQL: "attributes ->> ? = ?", Args: []any{key, toString(n.Value)}}, nil
		case "in", "not_in":
			arr := strSlice(n.Value)
			if cmp == "not_in" {
				return &SegmentCondition{SQL: "COALESCE(attributes ->> ?, '') NOT IN (?)", Args: []any{key, arr}}, nil
			}
			return &SegmentCondition{SQL: "attributes ->> ? IN (?)", Args: []any{key, arr}}, nil
		case "contains":
			return &SegmentCondition{SQL: "attributes -> ? @> ?::jsonb", Args: []any{key, jsonString(toString(n.Value))}}, nil
		case "gt", "gte", "lt", "lte":
			num, _ := toFloat(n.Value)
			op := map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[cmp]
			return &SegmentCondition{
				SQL:  "(attributes ->> ?) ~ '^-?[0-9]+(\\.[0-9]+)?$' AND (attributes ->> ?)::numeric " + op + " ?",
				Args: []any{key, key, num},
			}, nil
		}
	case field == "event.sent" || field == "event.delivered":
		m, _ := n.Value.(map[string]any)
		days, _ := toInt(m["days"])
		min, _ := toInt(m["min"])
		if min == 0 {
			// 与 EvalSegmentTree 的 COUNT(*) >= 0 一致：0 次事件联系人也必须命中。
			return &SegmentCondition{SQL: "TRUE"}, nil
		}
		if field == "event.delivered" {
			return &SegmentCondition{
				SQL: "id IN (SELECT contact_id FROM mail_logs WHERE contact_id IS NOT NULL AND status = 'delivered' " +
					"AND COALESCE(delivered_at, create_time) >= now() - (? || ' days')::interval GROUP BY contact_id HAVING COUNT(*) >= ?)",
				Args: []any{days, min},
			}, nil
		}
		return &SegmentCondition{
			SQL: "id IN (SELECT contact_id FROM mail_logs WHERE contact_id IS NOT NULL AND status IN ('sent','delivered') " +
				"AND COALESCE(sent_at, create_time) >= now() - (? || ' days')::interval GROUP BY contact_id HAVING COUNT(*) >= ?)",
			Args: []any{days, min},
		}, nil
	case isSegmentEventField(field):
		m, _ := n.Value.(map[string]any)
		days, _ := toInt(m["days"])
		min, _ := toInt(m["min"])
		if min == 0 {
			return &SegmentCondition{SQL: "TRUE"}, nil
		}
		eventType := strings.TrimPrefix(field, "event.")
		return &SegmentCondition{
			SQL: "id IN (SELECT contact_id FROM mail_campaign_events WHERE event_type = ? " +
				"AND is_bot = false AND create_time >= now() - (? || ' days')::interval GROUP BY contact_id HAVING COUNT(*) >= ?)",
			Args: []any{eventType, days, min},
		}, nil
	}
	return nil, conditionInvalid("无法编译该条件")
}

func compileTimeLeaf(field, cmp string, value any) (*SegmentCondition, error) {
	switch cmp {
	case "is_set":
		return &SegmentCondition{SQL: field + " IS NOT NULL"}, nil
	case "is_not_set":
		return &SegmentCondition{SQL: field + " IS NULL"}, nil
	}
	days, _ := toInt(value)
	switch cmp {
	case "within_days":
		return &SegmentCondition{SQL: field + " >= now() - (? || ' days')::interval", Args: []any{days}}, nil
	case "before_days":
		return &SegmentCondition{SQL: field + " < now() - (? || ' days')::interval", Args: []any{days}}, nil
	}
	return nil, conditionInvalid("时间字段操作符不合法")
}

func conditionInvalid(msg string) error {
	return fmt.Errorf("%w：%s", mailenums.Err(mailenums.ErrSegmentCondInvalid), msg)
}

// IsSegmentConditionInvalid 判断错误是否属于条件树非法（对外统一业务错误）。
func IsSegmentConditionInvalid(err error) bool {
	return errors.Is(err, mailenums.Err(mailenums.ErrSegmentCondInvalid))
}

func strSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return []string{toString(v)}
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s := toString(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func uintSlice(v any) []uint64 {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]uint64, 0, len(arr))
	for _, item := range arr {
		if n, ok := toInt(item); ok && n > 0 {
			out = append(out, uint64(n))
		}
	}
	return out
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
