package unit

import (
	"context"
	"testing"

	usermodel "go_wp/internal/module/user/model"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func newModel(t *testing.T) *usermodel.UserModel {
	t.Helper()
	db, err := support.NewPGTestDB(t)
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用：%v", err)
		return nil
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	return usermodel.NewUserModel(db)
}

func mkUser(t *testing.T, m *usermodel.UserModel, username, email string) *usermodel.UserEntity {
	t.Helper()
	e := &usermodel.UserEntity{Username: username, Email: email, Status: usermodel.UserStatusActive}
	if err := m.Create(context.Background(), e); err != nil {
		t.Fatalf("建用户 %s 失败: %v", username, err)
	}
	return e
}

func TestUserPreferencesPersistUncheckedFlags(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	m := usermodel.NewUserModel(db)
	user := mkUser(t, m, "preferences", "preferences@example.invalid")
	initial := usermodel.UserPreferences{PageSize: 20, ProfileVisibility: "public", EmailNotify: true, ShowOnline: true}
	if account, err := m.GetAccount(t.Context(), user.ID, initial); err != nil || account.Preferences != initial {
		t.Fatalf("首次保存前应使用默认偏好：%v, %v", account, err)
	}
	for _, tc := range []struct {
		name string
		want [3]bool // 邮件、短信、公开在线状态，与回读顺序一致。
	}{
		{"首次保存取消默认勾选项", [3]bool{false, true, false}},
		{"已有偏好全部勾选", [3]bool{true, true, true}},
		{"已有偏好全部取消", [3]bool{false, false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := m.UpdatePreferences(t.Context(), user.ID, usermodel.UserPreferences{
				PageSize: 20, ProfileVisibility: "public",
				EmailNotify: tc.want[0], SmsNotify: tc.want[1], ShowOnline: tc.want[2],
			})
			if err != nil {
				t.Fatal(err)
			}
			account, err := m.GetAccount(t.Context(), user.ID, initial)
			if err != nil {
				t.Fatalf("回读偏好失败：%v", err)
			}
			pref := account.Preferences
			if got := [3]bool{pref.EmailNotify, pref.SmsNotify, pref.ShowOnline}; got != tc.want {
				t.Errorf("偏好回读 %v，不等于本次保存 %v", got, tc.want)
			}
		})
	}
}

func TestCountByExistenceExcludesSelf(t *testing.T) {
	m := newModel(t)
	if m == nil {
		return
	}
	ctx := context.Background()
	mkUser(t, m, "alice", "alice@example.com")
	b := mkUser(t, m, "bob", "bob@example.com")

	t.Run("排除自身后不该把自己算成冲突", func(t *testing.T) {

		got, err := m.CountByExistence(ctx, "bob", "bob@example.com", b.ID)
		if err != nil {
			t.Fatalf("查重失败: %v", err)
		}
		if got != 0 {
			t.Fatalf("排除自身后应无冲突，实得 %d（说明「自身被用户名条件捞了回来」，OR/AND 分组有误）", got)
		}
	})

	t.Run("该报冲突时仍然要报", func(t *testing.T) {

		got, err := m.CountByExistence(ctx, "alice", "bob@example.com", b.ID)
		if err != nil {
			t.Fatalf("查重失败: %v", err)
		}
		if got != 1 {
			t.Fatalf("用户名为他人占用应计 1 条冲突，实得 %d", got)
		}
	})

	t.Run("邮箱被他人占用也要报", func(t *testing.T) {
		got, err := m.CountByExistence(ctx, "bob", "alice@example.com", b.ID)
		if err != nil {
			t.Fatalf("查重失败: %v", err)
		}
		if got != 1 {
			t.Fatalf("邮箱为他人占用应计 1 条冲突，实得 %d", got)
		}
	})

	t.Run("自己那条唯一索引仍然占着位置", func(t *testing.T) {

		got, err := m.CountByExistence(ctx, "alice", "alice@example.com", 0)
		if err != nil {
			t.Fatalf("查重失败: %v", err)
		}
		if got != 1 {
			t.Fatalf("不排除任何行时应命中 a 自己，实得 %d", got)
		}
	})
}

func TestListRolesByIDsReadsMetadata(t *testing.T) {
	m := newModel(t)
	if m == nil {
		return
	}
	ctx := context.Background()
	u := &usermodel.UserEntity{
		Username: "vipuser",
		Email:    "vipuser@example.com",
		Status:   usermodel.UserStatusActive,
		Metadata: usermodel.JSONMap{"roles": []any{"vip", "wholesaler"}},
	}
	if err := m.Create(ctx, u); err != nil {
		t.Fatalf("建用户失败: %v", err)
	}
	got, err := m.ListRolesByIDs(ctx, []uint64{u.ID})
	if err != nil {
		t.Fatalf("ListRolesByIDs 失败: %v", err)
	}
	if len(got[u.ID]) != 2 || got[u.ID][0] != "vip" || got[u.ID][1] != "wholesaler" {
		t.Fatalf("期望读出 [vip wholesaler]，实得 %#v", got[u.ID])
	}
}

func TestSoftDeletedUserAllowsReuse(t *testing.T) {
	m := newModel(t)
	if m == nil {
		return
	}
	ctx := context.Background()
	first := mkUser(t, m, "reusable", "reusable@example.com")
	if err := m.SoftDelete(ctx, first.ID, *first.CreateTime); err != nil {
		t.Fatalf("软删用户失败: %v", err)
	}
	count, err := m.CountByExistence(ctx, "reusable", "reusable@example.com", 0)
	if err != nil {
		t.Fatalf("查重失败: %v", err)
	}
	if count != 0 {
		t.Fatalf("软删后 CountByExistence 应为 0，实得 %d", count)
	}
	second := mkUser(t, m, "reusable", "reusable@example.com")
	if second.ID == first.ID {
		t.Fatal("软删后应允许重新创建同用户名/邮箱的新用户")
	}
}
