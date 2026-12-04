package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 后台空态容器统一由公共部件输出。
const emptyStateBudget = 0

const emptyStatePartial = "pkg/view/ui/templates/admin/partials/empty_state_shell.html"

// 后台徽标统一由公共部件输出。
const badgeBudget = 0

const badgePartial = "pkg/view/ui/templates/admin/partials/badge.html"

func TestEmptyStateMarkupStaysInPartial(t *testing.T) {
	partial, err := os.ReadFile(filepath.Join(repoRoot(t), emptyStatePartial))
	if err != nil {
		t.Fatalf("空态片段读不到（后台唯一的空态形态就是它）: %v", err)
	}
	if !strings.Contains(string(partial), `<div class="empty-state" role="status">`) {
		t.Fatal("空态片段必须是容器本身：<div class=\"empty-state\" role=\"status\">（读屏用户靠 role 得知零结果）")
	}

	count := 0
	files := 0
	err = filepath.WalkDir(filepath.Join(repoRoot(t), "internal/templates/admin"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		if strings.HasSuffix(filepath.ToSlash(path), emptyStatePartial) {
			return nil
		}
		body, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		n := strings.Count(string(body), `<div class="empty-state"`)
		if n > 0 {
			files++
			count += n
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描后台模板失败: %v", err)
	}
	if count != emptyStateBudget {
		t.Fatalf("手写空态容器 %d 处（%d 个文件），预算 %d 处：\n"+
			"· 多出来 = 新写了一处空态 → 改用 {{include \"../partials/empty_state.html\" map(\"title\", …)}}\n"+
			"· 变少 = 已经收口 → 把本文件的 emptyStateBudget 改成 %d（预算只减不增）",
			count, files, emptyStateBudget, count)
	}
}

func TestBadgeMarkupStaysInPartial(t *testing.T) {
	partial, err := os.ReadFile(filepath.Join(repoRoot(t), badgePartial))
	if err != nil {
		t.Fatalf("徽标片段读不到: %v", err)
	}
	if !strings.Contains(string(partial), `<span class="badge badge-{{.Tone}}">{{.Label}}</span>`) {
		t.Fatal("徽标片段必须是唯一形态：<span class=\"badge badge-{{.Tone}}\">{{.Label}}</span>（T9 起入参是 ui.BadgeProps）")
	}

	count := 0
	err = filepath.WalkDir(filepath.Join(repoRoot(t), "internal/templates/admin"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") || strings.HasSuffix(filepath.ToSlash(path), badgePartial) {
			return nil
		}
		body, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		count += strings.Count(string(body), `<span class="badge badge-`)
		return nil
	})
	if err != nil {
		t.Fatalf("扫描后台模板失败: %v", err)
	}
	if count != badgeBudget {
		t.Fatalf("手写徽标 %d 处，预算 %d 处：\n"+
			"· 多出来 = 新写了一处徽标 → 改用 {{badge(\"tone\", …)}}\n"+
			"· 变少 = 已经收口 → 把本文件的 badgeBudget 改成 %d（预算只减不增）",
			count, badgeBudget, count)
	}
}
