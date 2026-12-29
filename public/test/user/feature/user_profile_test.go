package feature

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	usercontract "go_wp/internal/module/user/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

func TestUserProfileReadsDateAndClearsStoredFields(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	u := &usermodel.UserEntity{Username: "profile"}
	if err := f.m.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	const seed = `{"other":"kept","profile":{"first_name":"张","last_name":"三","gender":2,"birthday":"2000-02-29","bio":"介绍","website":"example.com","locale":"zh-CN","timezone":"Asia/Shanghai","country":"CN","province":"浙江","city":"杭州","address":"西湖区","postcode":"310000","phone":"123","company":"示例","create_time":"2026-01-01T10:20:30+08:00","update_time":null}}`
	if err := f.db.Model(&usermodel.UserEntity{}).Where("id = ?", u.ID).UpdateColumn("item", seed).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.svc.UpdateProfile(ctx, &userdto.UpdateProfileReq{UserID: u.ID, Nickname: "不应保存", Birthday: "2001-02-29"}); facing.KeyOf(err) != userenums.ErrInvalidParam {
		t.Fatalf("无效日期应拒绝保存，得到 %v", err)
	}
	account, err := f.svc.GetAccount(ctx, u.ID)
	if err != nil || account.Nickname != "" || account.Birthday != "2000-02-29" || account.ProfileLocale != "zh-CN" || account.Company != "示例" || account.Phone != "123" || account.Gender != 2 {
		t.Fatalf("日期或已有资料不一致 %+v %v", account, err)
	}
	if err := f.svc.UpdateProfile(ctx, &userdto.UpdateProfileReq{UserID: u.ID, Nickname: "只留昵称"}); err != nil {
		t.Fatal(err)
	}
	var row struct {
		Nickname string
		Item     []byte
	}
	if err := f.db.Model(&usermodel.UserEntity{}).Select("nickname", "item").Where("id = ?", u.ID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	var item struct {
		Other   string         `json:"other"`
		Profile map[string]any `json:"profile"`
	}
	if err := json.Unmarshal(row.Item, &item); err != nil {
		t.Fatal(err)
	}
	p := item.Profile
	if row.Nickname != "只留昵称" || item.Other != "kept" || len(p) != 17 || p["gender"] != float64(0) || p["create_time"] != "2026-01-01T10:20:30+08:00" || p["update_time"] == nil {
		t.Fatalf("资料覆盖写入的范围或时间错误 %s", row.Item)
	}
	for _, key := range []string{"first_name", "last_name", "birthday", "bio", "website", "locale", "timezone", "country", "province", "city", "address", "postcode", "phone", "company"} {
		if value, ok := p[key]; !ok || value != nil {
			t.Errorf("%s 必须显式清空，得到 %v", key, value)
		}
	}
	if err := f.m.SoftDelete(ctx, u.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.UpdateProfile(ctx, &userdto.UpdateProfileReq{UserID: u.ID, FirstName: "已删除"}); facing.KeyOf(err) != userenums.ErrUserNotFound {
		t.Fatalf("不得写入已删除账号，得到 %v", err)
	}
}

func TestUserProfileExcludedFromOrdinaryAccounts(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	u := &usermodel.UserEntity{Username: "private"}
	if err := f.m.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.UpdateProfile(ctx, &userdto.UpdateProfileReq{UserID: u.ID, Phone: "private-phone"}); err != nil {
		t.Fatal(err)
	}
	updates := map[string]any{"item": "{}", "status": usermodel.UserStatusDisabled}
	if err := f.m.PatchTx(ctx, f.db, u.ID, updates); !errors.Is(err, gorm.ErrInvalidField) {
		t.Fatalf("普通更新应拒绝私有字段 %v", err)
	}
	if n, err := f.m.UpdateBatchTx(ctx, f.db, []uint64{u.ID}, updates); n != 0 || !errors.Is(err, gorm.ErrInvalidField) {
		t.Fatalf("批量更新不应接收私有字段 %d %v", n, err)
	}

	const probe = "test:user_private_projection"
	checked := 0
	if err := f.db.Callback().Query().After("gorm:query").Register(probe, func(tx *gorm.DB) {
		if tx.Statement.Table != "users" {
			return
		}
		columns, _, _ := strings.Cut(tx.Statement.SQL.String(), " FROM ")
		if strings.Contains(strings.ToLower(columns), "count(") {
			return
		}
		checked++
		if strings.Contains(columns, "*") || strings.Contains(columns, "item") || strings.Contains(strings.ReplaceAll(columns, "metadata", ""), "meta") {
			t.Errorf("普通查询读取私有列 %s", columns)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.db.Callback().Query().Remove(probe); err != nil {
			t.Error(err)
		}
	}()
	if _, err := f.m.GetByID(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	list, count, err := f.m.List(ctx, usermodel.UserFilter{Status: usermodel.UserStatusActive}, func(int64) (int, int) { return 0, 10 })
	if err != nil || count != 1 || len(list) != 1 || checked != 2 {
		t.Fatalf("单个账号和列表都应保留原账号，命中 %d 项查询，账号数 %d，错误 %v", checked, count, err)
	}
}

func TestGuestUserProfileTransaction(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	in := &usercontract.GuestAccountInput{Email: "guest@example.invalid", Name: "Jane Doe", City: "杭州"}
	stop := errors.New("模拟订单写入失败")
	err := f.m.Transaction(ctx, func(tx *gorm.DB) error {
		result, err := f.svc.EnsureGuestAccountTx(ctx, tx, in)
		if err != nil {
			return err
		}
		if !result.Created || result.UserID == 0 || result.PendingMail == nil {
			return errors.New("应在事务内新建账号并延后发送通知")
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if _, err := f.m.GetByEmail(ctx, in.Email); !errors.Is(err, gorm.ErrRecordNotFound) || len(f.mail.calls) != 0 {
		t.Fatalf("回滚后不得遗留账号资料或发送通知 %v", err)
	}
	result, err := f.svc.EnsureGuestAccount(ctx, in)
	if err != nil || !result.Created || result.UserID == 0 || !result.PasswordMailed {
		t.Fatalf("独立开户失败 %+v %v", result, err)
	}
	in.Name, in.City = "Other", "北京"
	again, err := f.svc.EnsureGuestAccount(ctx, in)
	if err != nil || again.Created || again.UserID != result.UserID || len(f.mail.calls) != 1 {
		t.Fatalf("既有账号不应重复创建 %+v %v", again, err)
	}
	account, err := f.svc.GetAccount(ctx, result.UserID)
	if err != nil || account.FirstName != "Jane" || account.LastName != "Doe" || account.City != "杭州" {
		t.Fatalf("不得用新账单覆盖已有资料 %+v %v", account, err)
	}
}

func TestGuestUserProfileUsernameLookupFailure(t *testing.T) {
	f := newUserFixture(t)
	ctx := t.Context()
	if err := f.m.Create(ctx, &usermodel.UserEntity{Username: "already"}); err != nil {
		t.Fatal(err)
	}
	const probe = "test:guest_username_failure"
	failure := errors.New("模拟用户名查重失败")
	if err := f.db.Callback().Query().After("gorm:query").Register(probe, func(tx *gorm.DB) {
		if tx.Statement.Table == "users" && strings.Contains(tx.Statement.SQL.String(), "lower(username)") {
			if err := tx.AddError(failure); !errors.Is(err, failure) {
				t.Errorf("故障注入失败 %v", err)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.db.Callback().Query().Remove(probe); err != nil {
			t.Error(err)
		}
	}()
	const email = "already@example.invalid"
	if result, err := f.svc.EnsureGuestAccount(ctx, &usercontract.GuestAccountInput{Email: email, Name: "访客"}); !errors.Is(err, failure) || result != nil {
		t.Fatalf("查重失败时必须终止开户并返回原错误，结果 %+v，错误 %v", result, err)
	}
	if _, err := f.m.GetByEmail(ctx, email); !errors.Is(err, gorm.ErrRecordNotFound) || len(f.mail.calls) != 0 {
		t.Fatalf("查重失败后不得创建账号或发送通知 %v", err)
	}
}
