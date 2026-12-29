package feature

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

func TestUserPreferencesConcurrentProfile(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	u := &usermodel.UserEntity{Username: "writer", Metadata: usermodel.JSONMap{"roles": []string{"member"}}}
	if err := f.m.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	const seed = `{"other":"private-key","preferences":{"create_time":"2026-01-01T00:00:00Z","update_time":null,"extra":"retained","locale":null,"email_notify":false,"theme":"old"}}`
	if err := f.db.Model(&usermodel.UserEntity{}).Where("id = ?", u.ID).UpdateColumn("meta", seed).Error; err != nil {
		t.Fatal(err)
	}
	account, err := f.svc.GetAccount(ctx, u.ID)
	if err != nil || account.EmailNotify || !account.ShowOnline || account.PageSize != 20 || account.Theme != "old" || account.Locale != "" {
		t.Fatalf("偏好应区分缺项和显式关闭，得到 %+v，错误 %v", account, err)
	}

	start := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-start
		done <- f.svc.UpdateProfile(ctx, &userdto.UpdateProfileReq{UserID: u.ID, Nickname: "新昵称", Locale: "en-US"})
	}()
	go func() {
		<-start
		done <- f.svc.UpdatePreference(ctx, &userdto.UpdatePreferenceReq{UserID: u.ID, Locale: "zh-CN", PageSize: 28, SmsNotify: true})
	}()
	close(start)
	if err := errors.Join(<-done, <-done); err != nil {
		t.Fatal(err)
	}

	account, err = f.svc.GetAccount(ctx, u.ID)
	if err != nil || account.Nickname != "新昵称" || account.ProfileLocale != "en-US" || account.Locale != "zh-CN" || account.PageSize != 28 || account.Theme != "" || !account.SmsNotify || account.ShowOnline {
		t.Fatalf("资料与偏好应同时生效，得到 %+v，错误 %v", account, err)
	}
	raw, err := json.Marshal(account)
	if err != nil || strings.Contains(string(raw), "private-key") || strings.Contains(string(raw), "retained") {
		t.Fatalf("账户响应不得包含私有字段，错误 %v", err)
	}
	roles, err := f.m.ListRolesByIDs(ctx, []uint64{u.ID})
	if err != nil || !slices.Equal(roles[u.ID], []string{"member"}) {
		t.Fatalf("业务角色不应受影响，得到 %+v，错误 %v", roles, err)
	}

	var row struct{ Meta, Metadata []byte }
	if err := f.db.Model(&usermodel.UserEntity{}).Select("meta", "metadata").Where("id = ?", u.ID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	var meta, metadata map[string]any
	if err := json.Unmarshal(row.Meta, &meta); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		t.Fatal(err)
	}
	p, ok := meta["preferences"].(map[string]any)
	if !ok || len(metadata) != 1 || meta["other"] != "private-key" || p["extra"] != "retained" || p["create_time"] != "2026-01-01T00:00:00Z" || p["update_time"] == nil {
		t.Fatalf("私有字段与首次设置时间应保留，修改时间应更新，得到 %s / %s", row.Meta, row.Metadata)
	}
	if p["page_size"] != float64(28) || p["profile_visibility"] != "public" || p["email_notify"] != false || p["sms_notify"] != true || p["show_online"] != false || p["theme"] != nil || p["id"] != nil || p["user_id"] != nil {
		t.Fatalf("偏好存储字段错误 %+v", p)
	}
}

func TestUserPreferencesGuardAccountWrites(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	u := &usermodel.UserEntity{Username: "protected"}
	if err := f.m.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	req := &userdto.UpdatePreferenceReq{UserID: u.ID, PageSize: 18, Theme: "private-theme"}
	if err := f.svc.UpdatePreference(ctx, req); err != nil {
		t.Fatal(err)
	}
	updates := map[string]any{"meta": "{}", "status": usermodel.UserStatusDisabled}
	if err := f.m.PatchTx(ctx, f.db, u.ID, updates); !errors.Is(err, gorm.ErrInvalidField) {
		t.Fatalf("普通写入应拒绝私有字段，得到 %v", err)
	}
	if n, err := f.m.UpdateBatchTx(ctx, f.db, []uint64{u.ID}, updates); n != 0 || !errors.Is(err, gorm.ErrInvalidField) {
		t.Fatalf("批量写入应拒绝私有字段，更新 %d，错误 %v", n, err)
	}
	ordinary, err := f.m.GetByID(ctx, u.ID)
	if err != nil || ordinary.Status != usermodel.UserStatusActive {
		t.Fatalf("拒绝后不得部分更新 %+v %v", ordinary, err)
	}
	raw, err := json.Marshal(ordinary)
	if err != nil || strings.Contains(string(raw), "private-theme") {
		t.Fatalf("常规用户查询不得泄露偏好，错误 %v", err)
	}
	if err := f.m.ReplaceTx(ctx, f.db, ordinary); err != nil {
		t.Fatal(err)
	}
	account, err := f.svc.GetAccount(ctx, u.ID)
	if err != nil || account.Theme != req.Theme {
		t.Fatalf("账号整体更新不应覆盖偏好，得到 %+v，错误 %v", account, err)
	}

	if err := f.m.SoftDelete(ctx, u.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	req.Theme = "forbidden"
	err = f.svc.UpdatePreference(ctx, req)
	if status, ok := facing.StatusOf(err); !ok || status != http.StatusNotFound || facing.KeyOf(err) != userenums.ErrUserNotFound {
		t.Fatalf("已删除账号不得写入偏好，得到 %v", err)
	}
	if _, err := f.svc.GetAccount(ctx, u.ID); facing.KeyOf(err) != userenums.ErrUserNotFound {
		t.Fatalf("已删除账号不得读取偏好，得到 %v", err)
	}
}
