package lighthouse

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
)

const (
	maxCategoryIssues = 20
	maxAuditLocations = 3
)

var auditID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,79}$`)

// 非性能分类直接按 Lighthouse 的 auditRefs 归属。同一检查（如 image-alt）可同时影响多个分类。
// 每项先列一个定位，再补充更多位置，避免同一种问题占用整个分类的诊断名额。
func (l *locator) categoryIssues(id string, refs []auditRef, audits map[string]audit) ([]Issue, error) {
	type failure struct {
		impact    float64
		locations []Issue
	}
	var failures []failure
	for _, ref := range refs {
		if ref.Group == "hidden" {
			continue
		}
		a, ok := audits[ref.ID]
		if !ok || !auditID.MatchString(ref.ID) || ref.Weight < 0 {
			return nil, errors.New("Lighthouse 分类检查引用无效 " + id)
		}
		switch a.ScoreDisplayMode {
		case "manual", "notApplicable", "informative":
			continue
		case "error":
			if ref.Weight == 0 {
				continue
			}
			return nil, errors.New("Lighthouse 计分检查失败 " + id)
		}
		if a.Score == nil || *a.Score < 0 || *a.Score > 1 {
			return nil, errors.New("Lighthouse 检查分数无效 " + id)
		}
		// 对齐报告展示的通过线。可自动判定失败但权重为零的建议也保留。
		if *a.Score >= 0.9 {
			continue
		}
		failures = append(failures, failure{ref.Weight * (1 - *a.Score), l.locations(id, ref.ID, a.rows())})
	}
	slices.SortStableFunc(failures, func(a, b failure) int { return cmp.Compare(b.impact, a.impact) })
	var out []Issue
	for n := 0; n < maxAuditLocations; n++ {
		for _, f := range failures {
			if n < len(f.locations) {
				out = append(out, f.locations[n])
				if len(out) >= maxCategoryIssues {
					return out, nil
				}
			}
		}
	}
	return out, nil
}

func (l *locator) locations(category, kind string, rows []row) []Issue {
	var nodes, resources []Issue
	for _, r := range rows {
		id, name := l.locate(r)
		i := Issue{Category: category, Kind: kind, NodeID: id, Resource: name}
		if id != "" && !slices.Contains(nodes, i) {
			nodes = append(nodes, i)
			if len(nodes) == maxAuditLocations {
				return nodes
			}
		} else if id == "" && name != "" && len(resources) < maxAuditLocations && !slices.Contains(resources, i) {
			resources = append(resources, i)
		}
	}
	if len(nodes)+len(resources) == 0 {
		return []Issue{{Category: category, Kind: kind}}
	}
	return append(nodes, resources[:min(len(resources), maxAuditLocations-len(nodes))]...)
}
