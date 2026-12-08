package feature

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	usermodel "go_wp/internal/module/user/model"
)

// 后台「新建客户」全链路：抽屉表单 → /api/customer/create → 一次性口令回执 + 真实落库。
func TestCustomerCreateEndpoint(t *testing.T) {
	env := newCustomerE2EEnv(t)
	if env == nil {
		return
	}
	ctx := context.Background()

	t.Run("自动生成口令并按邮箱前缀派生用户名", func(t *testing.T) {
		rec := env.post(t, "/api/customer/create", url.Values{
			"email":       {"li.lei@example.com"},
			"displayName": {"李雷"},
			"phone":       {"13800000000"},
			"remark":      {"门店导入"},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("创建客户应 200，实际 %d（%s）", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "li.lei") {
			t.Errorf("回执应带派生出的用户名 li.lei：%s", body)
		}
		if !strings.Contains(body, "customer-created-password") {
			t.Errorf("自动生成口令时回执必须展示一次性口令块：%s", body)
		}

		var user usermodel.UserEntity
		if err := env.db.Where("email = ?", "li.lei@example.com").Take(&user).Error; err != nil {
			t.Fatalf("客户没有落库：%v", err)
		}
		if user.Username != "li.lei" {
			t.Errorf("用户名 = %q，期望 li.lei", user.Username)
		}
		if user.Status != usermodel.UserStatusActive {
			t.Errorf("后台建的账号应直接激活，状态 = %d", user.Status)
		}
		if user.EmailVerifiedAt == nil {
			t.Error("后台建的账号应视为邮箱已验证")
		}
		if user.Password == "" || user.Password == "12345678" {
			t.Errorf("口令必须是 bcrypt 哈希而不是明文（%q）", user.Password)
		}
		if ptr := user.Metadata["phone"]; ptr != "13800000000" {
			t.Errorf("metadata.phone = %v，期望 13800000000", ptr)
		}
	})

	t.Run("显式口令不回显", func(t *testing.T) {
		rec := env.post(t, "/api/customer/create", url.Values{
			"email":    {"explicit@example.com"},
			"username": {"explicit"},
			"password": {"Pa55word!"},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("创建客户应 200，实际 %d（%s）", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "customer-created-password") {
			t.Errorf("运营自填口令时不该回显口令块：%s", rec.Body.String())
		}
	})

	t.Run("重复邮箱被拒绝且不落库", func(t *testing.T) {
		rec := env.post(t, "/api/customer/create", url.Values{"email": {"dup@example.com"}})
		if rec.Code != http.StatusOK {
			t.Fatalf("首次创建应 200，实际 %d（%s）", rec.Code, rec.Body.String())
		}
		before := countUsers(t, env, "dup@example.com")
		rec = env.post(t, "/api/customer/create", url.Values{"email": {"DUP@example.com"}})
		if rec.Code == http.StatusOK {
			t.Fatalf("重复邮箱必须被拒，实际 200（%s）", rec.Body.String())
		}
		if got := countUsers(t, env, "dup@example.com"); got != before {
			t.Errorf("拒绝后不该多出账号：%d → %d", before, got)
		}
	})

	t.Run("非法邮箱按参数错误拒绝", func(t *testing.T) {
		rec := env.post(t, "/api/customer/create", url.Values{"email": {"not-an-email"}})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("非法邮箱应 400，实际 %d（%s）", rec.Code, rec.Body.String())
		}
	})

	t.Run("重名用户名自动加序号", func(t *testing.T) {
		if rec := env.post(t, "/api/customer/create", url.Values{"email": {"taken@example.com"}, "username": {"taken"}}); rec.Code != http.StatusOK {
			t.Fatalf("首次创建应 200，实际 %d", rec.Code)
		}
		rec := env.post(t, "/api/customer/create", url.Values{"email": {"taken2@example.com"}, "username": {"taken"}})
		if rec.Code != http.StatusOK {
			t.Fatalf("重名应自动改名而不是失败，实际 %d（%s）", rec.Code, rec.Body.String())
		}
		var u usermodel.UserEntity
		if err := env.db.Where("email = ?", "taken2@example.com").Take(&u).Error; err != nil {
			t.Fatalf("账号没有落库：%v", err)
		}
		if u.Username != "taken-2" {
			t.Errorf("重名应派生 taken-2，实际 %q", u.Username)
		}
	})

	_ = ctx
}

func countUsers(t *testing.T, env *customerE2EEnv, email string) int64 {
	t.Helper()
	var n int64
	if err := env.db.Raw("SELECT COUNT(*) FROM users WHERE lower(email) = lower(?) AND deleted_at IS NULL", email).Scan(&n).Error; err != nil {
		t.Fatalf("统计账号失败：%v", err)
	}
	return n
}
