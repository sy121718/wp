package feature

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/public/test/support"
)

func seedProfileAdmin(t *testing.T, db *gorm.DB, username, email, phone string) *adminmodel.AdminEntity {
	t.Helper()
	name := "测试管理员"
	avatar := "/static/avatar.png"
	e := &adminmodel.AdminEntity{
		Username: username,
		Password: "not-used",
		Name:     &name,
		Email:    &email,
		Phone:    &phone,
		Avatar:   &avatar,
		Status:   adminmodel.AdminStatusActive,
	}
	if err := db.Create(e).Error; err != nil {
		t.Fatalf("造管理员失败: %v", err)
	}
	return e
}

func readProfileAdmin(t *testing.T, db *gorm.DB, id uint64) *adminmodel.AdminEntity {
	t.Helper()
	var e adminmodel.AdminEntity
	if err := db.First(&e, id).Error; err != nil {
		t.Fatalf("读管理员失败: %v", err)
	}
	return &e
}

func TestUpdateAdminProfileOnlyUpdatesSelfEditableFields(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := adminservice.NewService(db)
	ctx := context.Background()

	first := seedProfileAdmin(t, db, "profile_first", "profile_first@example.com", "13800000001")
	second := seedProfileAdmin(t, db, "profile_second", "profile_second@example.com", "13800000002")

	updated, err := svc.AdminProfileForPage(ctx, first.ID)
	if err != nil {
		t.Fatalf("读取资料失败: %v", err)
	}
	if updated.Username != first.Username {
		t.Fatalf("资料页读了错误的账号: %+v", updated)
	}

	err = svc.UpdateAdminProfile(ctx, first.ID, &admindto.AdminProfileUpdateReq{
		Name:   "新姓名",
		Email:  "profile_first_new@example.com",
		Phone:  "13800000003",
		Avatar: "/static/new-avatar.png",
	})
	if err != nil {
		t.Fatalf("保存资料失败: %v", err)
	}

	got := readProfileAdmin(t, db, first.ID)
	if got.Name == nil || *got.Name != "新姓名" {
		t.Fatalf("姓名未更新: %+v", got.Name)
	}
	if got.Email == nil || *got.Email != "profile_first_new@example.com" {
		t.Fatalf("邮箱未更新: %+v", got.Email)
	}
	if got.Phone == nil || *got.Phone != "13800000003" {
		t.Fatalf("手机未更新: %+v", got.Phone)
	}
	if got.Avatar == nil || *got.Avatar != "/static/new-avatar.png" {
		t.Fatalf("头像未更新: %+v", got.Avatar)
	}
	if got.Username != first.Username || got.Status != adminmodel.AdminStatusActive {
		t.Fatalf("自助保存改动了账号或状态: %+v", got)
	}

	// 同值保存不算冲突。
	if err := svc.UpdateAdminProfile(ctx, first.ID, &admindto.AdminProfileUpdateReq{
		Email: "profile_first_new@example.com",
		Phone: "13800000003",
	}); err != nil {
		t.Fatalf("同值保存应成功: %v", err)
	}

	// 与另一个管理员冲突时整次打回，且不改动任何字段。
	before := readProfileAdmin(t, db, first.ID)
	if err := svc.UpdateAdminProfile(ctx, first.ID, &admindto.AdminProfileUpdateReq{
		Name:  "不应落库",
		Email: "profile_second@example.com",
	}); !errors.Is(err, adminenums.Err(adminenums.ErrEmailExists)) {
		t.Fatalf("邮箱冲突应返回 ErrEmailExists，实际 %v", err)
	}
	afterEmailConflict := readProfileAdmin(t, db, first.ID)
	if afterEmailConflict.Name == nil || before.Name == nil || *afterEmailConflict.Name != *before.Name {
		t.Fatal("邮箱冲突时不应写入姓名")
	}

	if second.Phone == nil {
		t.Fatal("第二管理员的手机号缺失")
	}
	if err := svc.UpdateAdminProfile(ctx, first.ID, &admindto.AdminProfileUpdateReq{
		Phone: *second.Phone,
	}); !errors.Is(err, adminenums.Err(adminenums.ErrPhoneExists)) {
		t.Fatalf("手机冲突应返回 ErrPhoneExists，实际 %v", err)
	}
}
