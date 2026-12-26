package mailservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/httpclient"
	"go_wp/pkg/httpclient/ssrf"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	NodeTypeTrigger = "trigger"
	NodeTypeDelay   = "delay"
	NodeTypeEmail   = "email"

	NodeTypeBranch           = "branch"
	NodeTypeFilter           = "filter"
	NodeTypeListStatusBranch = "list_status_branch"
	NodeTypeABTest           = "ab_test"
	NodeTypeWebhook          = "webhook"
	NodeTypeTag              = "tag"
	NodeTypeEnd              = "end"
)

type AutomationDefinition struct {
	Schema int              `json:"schema"`
	Entry  string           `json:"entry"`
	Nodes  []AutomationNode `json:"nodes"`
}

type AutomationNode struct {
	Key    string         `json:"key"`
	Type   string         `json:"type"`
	Params map[string]any `json:"params,omitempty"`

	Out map[string]string `json:"out,omitempty"`

	Next string `json:"-"`
	Yes  string `json:"-"`
	No   string `json:"-"`

	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
}

func (n AutomationNode) outgoing() []string {
	filled := n.allOutlets()
	if len(filled) == 0 {
		return nil
	}
	names := make([]string, 0, len(filled))
	for name := range filled {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, filled[name])
	}
	return out
}

func ParseDefinition(raw map[string]any) (*AutomationDefinition, error) {
	if len(raw) == 0 {
		return nil, graphErr(mailenums.DetailGraphEmptyDefinition, "流程定义不能为空")
	}
	normalized, _ := normalizeDefinitionVersioned(raw)
	b, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	var def AutomationDefinition
	if err := json.Unmarshal(b, &def); err != nil {
		return nil, graphErr(mailenums.DetailGraphNotGraph,
			"流程定义不是合法的图结构: {reason}", "reason", err.Error())
	}
	def.Schema = automationSchemaV2
	if err := ValidateDefinition(&def); err != nil {
		return nil, err
	}
	return &def, nil
}

func ValidateDefinition(def *AutomationDefinition) error {
	if def == nil || len(def.Nodes) == 0 {
		return graphErr(mailenums.DetailGraphNoNode, "流程里至少要有一个节点")
	}

	byKey := make(map[string]AutomationNode, len(def.Nodes))
	order := make([]string, 0, len(def.Nodes))
	for _, n := range def.Nodes {
		key := strings.TrimSpace(n.Key)
		if key == "" {
			return graphErr(mailenums.DetailGraphNodeKeyMissing, "存在没有 key 的节点")
		}
		if _, dup := byKey[key]; dup {
			return graphErr(mailenums.DetailGraphNodeKeyDup, "节点 key 重复: {node}", "node", key)
		}
		if _, err := nodeArity(n); err != nil {

			return err
		}
		byKey[key] = n
		order = append(order, key)
	}

	entry := strings.TrimSpace(def.Entry)
	if entry == "" {
		return graphErr(mailenums.DetailGraphEntryMissing, "没有指定入口节点")
	}
	if _, ok := byKey[entry]; !ok {
		return graphErr(mailenums.DetailGraphEntryNotExist, "入口节点不存在: {node}", "node", entry)
	}

	for _, n := range def.Nodes {
		for _, to := range n.outgoing() {
			if _, ok := byKey[to]; !ok {
				return graphErr(mailenums.DetailGraphEdgeTargetMissing,
					"节点 {from} 指向了不存在的节点 {to}", "from", n.Key, "to", to)
			}
		}
	}

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(byKey))
	var visit func(key string, path []string) error
	visit = func(key string, path []string) error {
		switch color[key] {
		case gray:
			return graphErr(mailenums.DetailGraphCycle,
				"流程里有环: {path}", "path", strings.Join(append(path, key), " → "))
		case black:
			return nil
		}
		color[key] = gray
		n := byKey[key]
		for _, to := range n.outgoing() {
			if err := visit(to, append(path, key)); err != nil {
				return err
			}
		}
		color[key] = black
		return nil
	}
	if err := visit(entry, nil); err != nil {
		return err
	}

	var unreachable []string
	for _, key := range order {
		if color[key] == white {
			unreachable = append(unreachable, key)
		}
	}
	if len(unreachable) > 0 {
		return graphErr(mailenums.DetailGraphUnreachable,
			"有节点从入口走不到: {nodes}", "nodes", strings.Join(unreachable, ", "))
	}
	return nil
}

func nodeArity(n AutomationNode) (int, error) {
	key := strings.TrimSpace(n.Key)
	if unknown := unknownOutlets(n); len(unknown) > 0 {
		return 0, graphErrUnknownOutlet(key, unknown[0])
	}
	switch n.Type {
	case NodeTypeTrigger:

		return 1, nil
	case NodeTypeDelay:
		mins, _ := toInt(n.Params["minutes"])
		if mins <= 0 {
			return 0, graphErr(mailenums.DetailGraphNeedMinutes,
				"节点 {node}: 等待节点需要正数的 minutes", "node", key)
		}
		return 1, nil
	case NodeTypeEmail:
		if strings.TrimSpace(toString(n.Params["template_key"])) == "" {
			return 0, graphErr(mailenums.DetailGraphNeedTemplate,
				"节点 {node}: 发信节点需要 template_key", "node", key)
		}
		return 1, nil
	case NodeTypeFilter:
		filled := n.allOutlets()
		if filled[outletYes] == "" || filled[outletNo] == "" {
			return 0, graphErr(mailenums.DetailGraphNeedTwoArms,
				"节点 {node}: 条件分支需要 yes 与 no 两条出边", "node", key)
		}
		// 条件唯一形态是条件树（与分群共用白名单/结构）。这里做结构性校验；
		// 运行时由 EvalSegmentTree 做完整白名单与值校验。
		tree, ok := n.Params["tree"].(map[string]any)
		if !ok || len(tree) == 0 {
			return 0, graphErr(mailenums.DetailGraphNeedCondition,
				"节点 {node}: 条件分支需要至少一个条件", "node", key)
		}
		return 2, nil
	case NodeTypeTag:
		add := toStringSlice(n.Params["add"])
		remove := toStringSlice(n.Params["remove"])
		if len(add) == 0 && len(remove) == 0 {
			return 0, graphErr(mailenums.DetailGraphNeedTagAction,
				"节点 {node}: 标签节点需要 add 或 remove", "node", key)
		}
		return 1, nil
	case NodeTypeListStatusBranch:

		if err := requireAllOutlets(n, key); err != nil {
			return 0, err
		}
		return len(nodeOutlets(NodeTypeListStatusBranch)), nil
	case NodeTypeABTest:
		return checkABTest(n, key)
	case NodeTypeWebhook:
		raw := strings.TrimSpace(toString(n.Params["url"]))
		if raw == "" {
			return 0, graphErr(mailenums.DetailGraphNeedWebhookURL,
				"节点 {node}: 回调节点需要 https 地址", "node", key)
		}

		if uerr := ssrf.Check(context.Background(), raw, "https"); uerr != nil {
			return 0, graphErr(mailenums.DetailGraphWebhookDenied,
				"节点 {node}: 回调地址不允许指向内网", "node", key)
		}
		return 1, nil
	case NodeTypeEnd:
		return 0, nil
	default:
		return 0, graphErr(mailenums.DetailGraphUnknownNodeTyp,
			"节点 {node}: 未知节点类型: {type}", "node", key, "type", n.Type)
	}
}

func requireAllOutlets(n AutomationNode, key string) error {
	required := nodeOutlets(n.Type)
	filled := n.allOutlets()
	missing := make([]string, 0, len(required))
	for _, name := range required {
		if filled[name] == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return graphErr(mailenums.DetailGraphOutletMissing,
		"节点 {node}: 缺少出口 {outlet}", "node", key, "outlet", strings.Join(missing, ", "))
}

func checkABTest(n AutomationNode, key string) (int, error) {
	variants := abVariants(n.Params)
	if len(variants) < 2 || len(variants) > 5 {
		return 0, graphErr(mailenums.DetailGraphNeedVariants,
			"节点 {node}: 分流转需要 2–5 个变体", "node", key)
	}
	seen := make(map[string]bool, len(variants))
	total := 0
	for _, v := range variants {
		if seen[v.ID] {
			return 0, graphErr(mailenums.DetailGraphVariantDup,
				"节点 {node}: 变体 id 重复: {variant}", "node", key, "variant", v.ID)
		}
		if v.Weight < 0 {
			return 0, graphErr(mailenums.DetailGraphVariantWeightBad,
				"节点 {node}: 变体权重之和必须是 100（当前 {weight}）", "node", key,
				"weight", strconv.Itoa(v.Weight))
		}
		seen[v.ID] = true
		total += v.Weight
	}

	if total != 100 {
		return 0, graphErr(mailenums.DetailGraphVariantWeightBad,
			"节点 {node}: 变体权重之和必须是 100（当前 {weight}）", "node", key,
			"weight", strconv.Itoa(total))
	}

	filled := n.allOutlets()
	missing := make([]string, 0, len(variants))
	for _, v := range variants {
		if filled[v.ID] == "" {
			missing = append(missing, v.ID)
		}
	}
	if len(missing) > 0 {
		return 0, graphErr(mailenums.DetailGraphOutletMissing,
			"节点 {node}: 缺少出口 {outlet}", "node", key, "outlet", strings.Join(missing, ", "))
	}
	return len(variants), nil
}

type abVariant struct {
	ID     string
	Name   string
	Weight int
}

func abVariants(params map[string]any) []abVariant {
	if params == nil {
		return nil
	}
	list, ok := params["variants"].([]any)
	if !ok {
		return nil
	}
	out := make([]abVariant, 0, len(list))
	for _, item := range list {
		v, isMap := item.(map[string]any)
		if !isMap {
			continue
		}
		id := strings.TrimSpace(toString(v["id"]))
		if id == "" {
			continue
		}
		weight, _ := toInt(v["weight"])
		out = append(out, abVariant{ID: id, Name: toString(v["name"]), Weight: weight})
	}
	return out
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// toUint64 把 JSON 反序列化可能给出的各种数值/字符串形态统一成 uint64。
func toUint64(v any) (uint64, bool) {
	switch n := v.(type) {
	case uint64:
		return n, true
	case uint:
		return uint64(n), true
	case int:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int64:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case float64:
		if n < 0 || n != float64(uint64(n)) {
			return 0, false
		}
		return uint64(n), true
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return 0, false
		}
		parsed, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	}
	return 0, false
}

func toStringSlice(v any) []string {
	switch arr := v.(type) {
	case []string:
		return arr
	case []any:
		out := make([]string, 0, len(arr))
		for _, it := range arr {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

type GraphError struct {
	key  string
	args []string
	text string
}

func (e *GraphError) Error() string {
	if e == nil {
		return ""
	}
	return e.text
}

func (e *GraphError) Detail() string {
	if e == nil {
		return ""
	}
	return i18n.ErrorDetail(e.key, e.args...)
}

func graphErr(key, tmpl string, kv ...string) *GraphError {
	params := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		params[kv[i]] = kv[i+1]
	}
	text, ok := i18n.FillNamedPlaceholders(tmpl, params)
	if !ok {

		text = tmpl
	}
	return &GraphError{key: key, args: append([]string(nil), kv...), text: text}
}

func graphInvalidError(err error) error {
	var ge *GraphError
	if errors.As(err, &ge) {
		return fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrAutomationGraphInvalid), ge.Detail())
	}
	return mailenums.Err(mailenums.ErrAutomationGraphInvalid)
}

func graphInvalidRequestError(reason string) error {
	return fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrAutomationGraphInvalid),
		i18n.ErrorDetail(mailenums.DetailGraphRequestNotJSON, "reason", reason))
}

func listStatusOutlet(status string) string {
	switch status {
	case mailmodel.ContactStatusSubscribed:
		return outletActive
	case mailmodel.ContactStatusPending:
		return outletNonActive
	default:
		return outletNotInList
	}
}

func abOutletOf(runID uint64, node AutomationNode) (string, error) {
	variants := abVariants(node.Params)
	if len(variants) == 0 {
		return "", errors.New(mailenums.EncodeRunText(mailenums.RunKeyOutletMissing,
			map[string]string{mailenums.RunArgNode: node.Key, mailenums.RunArgOutlet: "variants"}))
	}
	bucket := int(bucketOf(runID, node.Key) % 100)
	acc := 0
	for _, v := range variants {
		acc += v.Weight
		if bucket < acc {
			if node.outlet(v.ID) == "" {
				return "", errors.New(mailenums.EncodeRunText(mailenums.RunKeyOutletMissing,
					map[string]string{mailenums.RunArgNode: node.Key, mailenums.RunArgOutlet: v.ID}))
			}
			return v.ID, nil
		}
	}

	return "", errors.New(mailenums.EncodeRunText(mailenums.RunKeyOutletMissing,
		map[string]string{mailenums.RunArgNode: node.Key, mailenums.RunArgOutlet: "weight"}))
}

func bucketOf(runID uint64, nodeKey string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < 8; i++ {
		h ^= (runID >> (8 * i)) & 0xff
		h *= prime64
	}
	for i := 0; i < len(nodeKey); i++ {
		h ^= uint64(nodeKey[i])
		h *= prime64
	}
	return h
}

func (s *Service) postWebhook(ctx context.Context, node AutomationNode) (int, error) {
	raw := strings.TrimSpace(toString(node.Params["url"]))
	if raw == "" {
		return 0, errors.New(mailenums.EncodeRunText(mailenums.RunKeyWebhookNoURL, nil))
	}

	if err := ssrf.Check(ctx, raw, "https"); err != nil {
		return 0, errors.New(mailenums.EncodeRunText(mailenums.RunKeyWebhookDenied, nil))
	}
	body, _ := json.Marshal(map[string]any{"node": node.Key, "params": node.Params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, raw, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := s.webhookClient
	if client == nil {
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: httpclient.NewSafeTransport(false, 10*time.Second),

			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("webhook 返回 %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}
