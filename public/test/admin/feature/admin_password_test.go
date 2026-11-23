package feature

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/public/test/support"
)

func seedPasswordAdmin(t *testing.T, db *gorm.DB, username, plain string) *adminmodel.AdminEntity {
	t.Helper()
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成测试密码失败: %v", err)
	}
	e := &adminmodel.AdminEntity{
		Username: username,
		Password: string(hashed),
		Status:   adminmodel.AdminStatusActive,
	}
	if err := db.Create(e).Error; err != nil {
		t.Fatalf("造管理员失败: %v", err)
	}
	return e
}

// TestUpdateAdminPasswordChecksOldThenWrites 走真实 PG：
// 不一致 / 旧密码错 / 新旧相同都在写库前打回，成功路径只改密码列。
func TestUpdateAdminPasswordChecksOldThenWrites(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := adminservice.NewService(db)
	ctx := context.Background()
	admin := seedPasswordAdmin(t, db, "password_admin", "oldpass123")

	req := func(old, next, confirm string) *admindto.AdminPasswordUpdateReq {
		return &admindto.AdminPasswordUpdateReq{OldPassword: old, NewPassword: next, ConfirmPassword: confirm}
	}

	if err := svc.UpdateAdminPassword(ctx, admin.ID, req("oldpass123", "newpass123", "newpass456")); !errors.Is(err, adminenums.Err(adminenums.ErrPasswordMismatch)) {
		t.Fatalf("两次新密码不一致应返回 ErrPasswordMismatch，实际 %v", err)
	}
	if err := svc.UpdateAdminPassword(ctx, admin.ID, req("wrong-old", "newpass123", "newpass123")); !errors.Is(err, adminenums.Err(adminenums.ErrOldPasswordWrong)) {
		t.Fatalf("旧密码错误应返回 ErrOldPasswordWrong，实际 %v", err)
	}
	if err := svc.UpdateAdminPassword(ctx, admin.ID, req("oldpass123", "oldpass123", "oldpass123")); !errors.Is(err, adminenums.Err(adminenums.ErrPasswordSame)) {
		t.Fatalf("新旧密码相同应返回 ErrPasswordSame，实际 %v", err)
	}

	var before adminmodel.AdminEntity
	if err := db.First(&before, admin.ID).Error; err != nil {
		t.Fatalf("读管理员失败: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(before.Password), []byte("oldpass123")); err != nil {
		t.Fatal("失败分支不应改动密码")
	}

	if err := svc.UpdateAdminPassword(ctx, admin.ID, req("oldpass123", "newpass123", "newpass123")); err != nil {
		t.Fatalf("正确旧密码应改密成功: %v", err)
	}
	var after adminmodel.AdminEntity
	if err := db.First(&after, admin.ID).Error; err != nil {
		t.Fatalf("读管理员失败: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(after.Password), []byte("newpass123")); err != nil {
		t.Fatal("新密码未写入")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(after.Password), []byte("oldpass123")); err == nil {
		t.Fatal("旧密码仍然可用")
	}
	if after.Username != admin.Username || after.Status != adminmodel.AdminStatusActive {
		t.Fatalf("改密不应改动账号或状态: %+v", after)
	}
}
