package membershipservice

import (
	membershipdto "go_wp/internal/module/membership/dto"
	"testing"
)

func TestAssignmentFilter(t *testing.T) {
	for _, raw := range []string{"-5", "9223372036854775808", "abc"} {
		f, active := AssignmentFilter("project", &membershipdto.AssignmentsPageQuery{UserID: raw, Source: " ", Page: 2})
		if f.UserID != 0 || active {
			t.Fatalf("非法用户 ID %q 启用了筛选 %+v", raw, f)
		}
	}
	f, active := AssignmentFilter("project", &membershipdto.AssignmentsPageQuery{UserID: "42", TierID: " 4", TierIDs: []string{"4", "-1", "3"}})
	if !active || f.UserID != 42 || f.TierID != 0 || len(f.TierIDs) != 2 || f.TierIDs[0] != 4 || f.TierIDs[1] != 3 {
		t.Fatalf("筛选结果错误 %+v", f)
	}
}
