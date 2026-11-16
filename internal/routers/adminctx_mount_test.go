package routers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 后台页面组由 admin 模块自己构造：权限上下文中间件要用它自己的授权服务。
// 判据因此落在模块的装配入口（路由文件）上，不在这里另拼一份中间件链。
var adminRouterPath = filepath.Join("..", "..", "internal", "module", "admin", "inbound", "http", "admin_router.go")

var permContextCall = regexp.MustCompile(`adminctx\.PermContextMiddleware\((\w+)\)`)

func TestPermContextMiddlewareMountShape(t *testing.T) {
	raw, err := os.ReadFile(adminRouterPath)
	if err != nil {
		t.Fatalf("读取 admin 模块装配入口失败: %v", err)
	}
	lines := strings.Split(string(raw), "\n")

	var args []string
	var idx []int
	for i, line := range lines {
		m := permContextCall.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		args = append(args, m[1])
		idx = append(idx, i)
	}
	if len(idx) != 2 {
		t.Fatalf("后台页面组应有且仅有 2 处 adminctx.PermContextMiddleware（/admin 与编辑器组），实际 %d 处：%v\n"+
			"少挂一处 → 那一组页面整片失去侧栏与按钮；多挂一处 → 同一请求装配两次。", len(idx), idx)
	}
	if args[0] != args[1] {
		t.Errorf("两条页面组的权限上下文用了不同实例（%q / %q）—— 同一进程里两份授权服务会分叉", args[0], args[1])
	}
	for _, i := range idx {
		// 顺序固定为「页面协议 → 会话 → CSRF → 权限上下文」：权限上下文先于会话跑
		// 就拿不到 user_id，集合恒为空。
		if i < 2 {
			t.Errorf("第 %d 行的挂载点上方缺少完整的中间件链", i+1)
			continue
		}
		if prev := strings.TrimSpace(lines[i-1]); !strings.Contains(prev, "builtin.SessionAuthMiddleware(), builtin.CSRFMiddleware(),") {
			t.Errorf("第 %d 行前一行不是「Session + CSRF」：%q", i+1, prev)
		}
		if proto := strings.TrimSpace(lines[i-2]); !strings.Contains(proto, "view.HTMLPage") {
			t.Errorf("第 %d 行上方两行不是页面协议：%q", i+1, proto)
		}
	}
}

func TestNoShellPermContextCallSites(t *testing.T) {
	root := filepath.Join("..", "..")

	for _, banned := range []string{"shell." + "PermContextMiddleware(", "shell." + "NavTree("} {
		var offenders []string
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case ".git", "node_modules", "vendor", "tmp", ".scratch":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			if strings.Contains(string(b), banned) {
				offenders = append(offenders, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历仓库失败: %v", err)
		}
		if len(offenders) > 0 {
			t.Errorf("旧入口 %s 仍有 %d 处引用：%v\n"+
				"装配与读取自 task-92 批 3 起在 internal/middleware/adminctx；加转发会让 shell 永远删不掉。",
				banned, len(offenders), offenders)
		}
	}
}