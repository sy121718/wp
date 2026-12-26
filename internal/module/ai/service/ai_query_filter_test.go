package aiservice

import (
	aidto "go_wp/internal/module/ai/dto"
	"testing"
)

func TestFilterExcludesFixedOwner(t *testing.T) {
	mine := SessionFilter(&aidto.SessionListReq{Users: []int64{123}}, 42)
	if HasSessionFilter(mine, true) || len(mine.CreateBys) != 1 || mine.CreateBys[0] != 42 {
		t.Fatalf("固定身份不是用户筛选 %+v", mine)
	}
	admin := SessionFilter(&aidto.SessionListReq{Users: []int64{123}}, 0)
	if !HasSessionFilter(admin, false) {
		t.Fatalf("缺少创建人筛选 %+v", admin)
	}
	filter, active := ToolCallFilter(&aidto.ToolCallListReq{Tool: " ", Statuses: []string{" ok ", "ok"}})
	if !active || filter.Tool != "" || filter.Status != "ok" || len(filter.Statuses) != 1 {
		t.Fatalf("工具筛选不一致 %+v", filter)
	}
}
