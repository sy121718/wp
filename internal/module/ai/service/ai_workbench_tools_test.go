package aiservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	admincontract "go_wp/internal/module/admin/contract"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
)

func TestRelevantMemoryScope(t *testing.T) {
	rows := []aimodel.Memory{
		{Category: "fact", MemoryKey: "仓库", Content: "雪梨存放在华东", Version: 2},
		{Category: "experience", MemoryKey: "仓库", Content: "打包优先用纸箱", Version: 3},
		{Category: "experience", MemoryKey: "marketing", Content: "English headline for the landing", Version: 1},
	}
	if got := selectMemoryContext(rows, "帮我看看晚餐菜单 for the market"); got != "" {
		t.Fatalf("无相关事实时不应注入记忆 %q", got)
	}
	rows = append(rows, aimodel.Memory{Category: "preference", MemoryKey: "表达", Content: "中文短句", Version: 1})
	got := selectMemoryContext(rows, "打包建议")
	if !strings.Contains(got, "纸箱 (v3)") || !strings.Contains(got, "中文短句") || strings.Contains(got, "雪梨") || strings.Contains(got, "English") {
		t.Fatal(got)
	}
	if got = selectMemoryContext(rows, "MARKETING"); !strings.Contains(got, "English") || strings.Contains(got, "打包") {
		t.Fatal(got)
	}
	for i := 0; i < 12; i++ {
		rows = append(rows, aimodel.Memory{Category: "preference", MemoryKey: fmt.Sprint(i), Content: "中文短句", Version: 1})
	}
	if got = selectMemoryContext(rows, strings.Repeat("q", 200000)+"雪梨"); strings.Count(got, " (v") != 8 || !strings.Contains(got, "雪梨") {
		t.Fatal(got)
	}
	s := &Service{}
	if _, err := s.RecallMemoryContext(context.Background(), 1, "", "", "test"); !errors.Is(err, ErrSessionChatUnavailable) {
		t.Fatal(err)
	}
	if _, err := s.RecallMemoryContext(context.Background(), 1, "", "site", "test"); !errors.Is(err, ErrInvalidParam) {
		t.Fatal(err)
	}
}

type navigationTestPort struct {
	admincontract.NavigationService
}

func (navigationTestPort) BuildAuthorizedTree(ctx context.Context, canAccess func(string, string) bool) ([]admincontract.MenuTreeNode, error) {
	nodes := []admincontract.MenuTreeNode{
		{Title: "外链", Path: "/admin/external", ExternalURL: "https://example.invalid", Method: "GET"},
		{Title: "隐藏", Path: "/admin/hidden", IsHidden: 1, Method: "GET"},
		{Title: "操作", Path: "/admin/save", Method: "POST"},
	}
	for _, page := range []string{"/admin/team", "/admin/private"} {
		if canAccess(page, "GET") {
			nodes = append(nodes, admincontract.MenuTreeNode{Title: "用户", Path: page, Method: "GET"})
		}
	}
	return []admincontract.MenuTreeNode{{Title: "系统", Children: nodes}}, nil
}

func TestFindAuthorizedAdminPages(t *testing.T) {
	s := &Service{pages: PageSources{Navigation: navigationTestPort{}, Access: func(uid int64) (WorkbenchAccess, error) {
		return WorkbenchAccess{Chat: uid == 15}, nil
	}, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return uid == 15 && method == "GET" && path == "/admin/team", nil
	}}}
	tools := NewOpenAPIToolProvider(nil, nil)
	tools.LinkAssistant(s)
	ctx := WithOverview(context.Background(), 15, "", "")
	for _, args := range []string{`{}`, `{"query":"系统"}`} {
		got, err := tools.Run(ctx, 15, "find_admin_pages", args)
		if err != nil || got.Status != aienums.ToolCallStatusOK || strings.Count(got.Text, "/admin/") != 1 || !strings.Contains(got.Text, "系统 用户 /admin/team") || !strings.Contains(got.Text, "未执行") {
			t.Fatal(got, err)
		}
	}
	if got, err := tools.Run(ctx, 16, "find_admin_pages", `{}`); err != nil || got.Status != aienums.ToolCallStatusForbidden {
		t.Fatal(got, err)
	}
	if got, err := tools.Run(ctx, 15, "find_admin_pages", `{"query":"不存在"}`); err != nil || strings.Contains(got.Text, "/admin/") {
		t.Fatal(got, err)
	}
	s.pages.CanAccess = func(context.Context, int64, string, string) (bool, error) { return false, context.Canceled }
	if _, err := tools.Run(ctx, 15, "find_admin_pages", `{}`); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
