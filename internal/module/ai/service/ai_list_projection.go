package aiservice

import (
	json "go_wp/pkg/jsonx"
)

// projectList 仅压缩已通过原接口鉴权、筛选和分页的结果，保留十进制原值和缺失值。
func projectList(path string, body []byte) (string, bool) {
	var columns []string
	switch path {
	case "/api/v1/products":
		columns = []string{"id", "skuCode", "name", "slug", "status", "defaultPrice", "priceMin", "priceMax", "variantCount", "stockTotal", "stockUnknown", "stockState"}
	case "/api/v1/pages":
		columns = []string{"id", "kind", "draftPath", "activePath", "draftVersion", "langStatus", "seoTitle"}
	default:
		return "", false
	}
	var env struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || len(env.Data) == 0 {
		return "", false
	}
	rows := make([][]json.RawMessage, 0, len(env.Data))
	for _, item := range env.Data {
		if item["id"] == nil {
			return "", false
		}
		if doc := item["draftDocument"]; doc != nil {
			var meta struct {
				Settings struct {
					SEO struct {
						Title json.RawMessage `json:"title"`
					} `json:"seo"`
				} `json:"settings"`
			}
			if json.Unmarshal(doc, &meta) == nil {
				item["seoTitle"] = meta.Settings.SEO.Title
			}
		}
		row := make([]json.RawMessage, len(columns))
		for i, col := range columns {
			row[i] = item[col]
			if row[i] == nil {
				row[i] = json.RawMessage("null")
			}
		}
		rows = append(rows, row)
	}
	out, e := json.Marshal(struct {
		Columns []string            `json:"columns"`
		Rows    [][]json.RawMessage `json:"rows"`
	}{columns, rows})
	if e != nil {
		return "", false
	}
	return string(out), true
}
