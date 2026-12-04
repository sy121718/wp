package builder

import (
	json "go_wp/pkg/jsonx"
	"sort"
	"strings"

	"go_wp/pkg/builder/components/globalref"
	"go_wp/pkg/builder/core"
)

func ReferencedBlockIDs(roots []*core.Node) []string {
	if len(roots) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	var walk func(n *core.Node)
	walk = func(n *core.Node) {
		if n == nil {
			return
		}
		if n.Type == globalref.Type {
			if id := blockIDOf(n.Props); id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	sort.Strings(out)
	return out
}

func blockIDOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var props struct {
		BlockID string `json:"blockId"`
	}
	if err := json.Unmarshal(raw, &props); err != nil {
		return ""
	}
	return strings.TrimSpace(props.BlockID)
}
