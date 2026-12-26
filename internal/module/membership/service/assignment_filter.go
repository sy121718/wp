package membershipservice

import (
	membershipdto "go_wp/internal/module/membership/dto"
	"strconv"
	"strings"
)

func AssignmentFilter(projectID string, q *membershipdto.AssignmentsPageQuery) (*membershipdto.ListAssignmentsReq, bool) {
	f := &membershipdto.ListAssignmentsReq{ProjectID: projectID, TierIDs: parseFilterTierIDs(q.TierID, q.TierIDs), Source: strings.TrimSpace(q.Source), Page: q.Page, Size: q.Limit}
	if len(f.TierIDs) == 1 {
		f.TierID = f.TierIDs[0]
	}
	if id, err := strconv.ParseInt(strings.TrimSpace(q.UserID), 10, 64); err == nil && id > 0 {
		f.UserID = uint64(id)
	}
	return f, len(f.TierIDs) > 0 || f.Source != "" || f.UserID > 0
}
func parseFilterTierIDs(single string, list []string) []int64 {
	var out []int64
	seen := make(map[int64]struct{}, len(list)+1)
	add := func(raw string) {
		v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || v <= 0 {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	add(single)
	for _, raw := range list {
		add(raw)
	}
	return out
}
