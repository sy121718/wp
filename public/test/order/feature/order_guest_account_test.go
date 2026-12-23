package feature

import (
	"context"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	orderdto "go_wp/internal/module/order/dto"
	userdto "go_wp/internal/module/user/dto"
)

type fakeMail struct {
	// 容器按 MailService 取用邮件能力，测试只走事务发送。
	mailcontract.MailService
	calls []*mailcontract.SendInput
}

func (f *fakeMail) SendTransactional(_ context.Context, in *mailcontract.SendInput) (*mailcontract.SendOutcome, error) {
	f.calls = append(f.calls, in)
	return &mailcontract.SendOutcome{Queued: true}, nil
}

func (f *fakeMail) findTemplate(key string) *mailcontract.SendInput {
	for _, c := range f.calls {
		if c.TemplateKey == key {
			return c
		}
	}
	return nil
}

func TestOrderCreateProvisionsGuestAccount(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "访客商品", 25, 5)

	res, err := f.orders.CreateOrder(ctx, f.createBaseReq(vid, 1))
	if err != nil {
		t.Fatalf("访客下单失败: %v", err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.ID})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}
	if detail.Head.UserID == nil {
		t.Fatalf("访客下单应自动开号并关联 user_id，否则他无处可查自己的订单")
	}

	var uid uint64
	if err := f.db.Raw("SELECT id FROM users WHERE lower(email) = lower(?)", detail.Head.CustomerEmail).Scan(&uid).Error; err != nil {
		t.Fatalf("按邮箱查账号失败: %v", err)
	}
	if uid == 0 || uid != *detail.Head.UserID {
		t.Fatalf("订单关联的账号与邮箱查到的不是同一个: %v vs %d", detail.Head.UserID, uid)
	}

	mail := f.mail.findTemplate("guest_account")
	if mail == nil {
		t.Fatalf("应发出 guest_account 邮件，实际发了 %d 封", len(f.mail.calls))
	}
	if mail.To != detail.Head.CustomerEmail {
		t.Fatalf("收件人应为下单邮箱，实际 %q", mail.To)
	}
	for _, k := range []string{"name", "username", "password", "site_name"} {
		v, ok := mail.Vars[k]
		if !ok || v == nil || v == "" {
			t.Fatalf("初始密码邮件的 %s 变量为空: %+v", k, mail.Vars)
		}
	}
}

func TestOrderCreateNeverResetsExistingAccountPassword(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	const email = "existing@example.com"

	reg, err := f.users.Register(ctx, &userdto.RegisterReq{
		Username: "already", Email: email, Password: "original-password-123",
	})
	if err != nil {
		t.Fatalf("预置账号注册失败: %v", err)
	}
	var before string
	if err := f.db.Raw("SELECT password FROM users WHERE id = ?", reg.UserID).Scan(&before).Error; err != nil {
		t.Fatalf("读原密码哈希失败: %v", err)
	}

	_, vid := f.addProduct(t, "已有账号商品", 10, 5)
	req := f.createBaseReq(vid, 1)
	req.CustomerEmail = email
	res, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatalf("已有账号邮箱下单应成功（只关联）: %v", err)
	}

	var after string
	if err := f.db.Raw("SELECT password FROM users WHERE id = ?", reg.UserID).Scan(&after).Error; err != nil {
		t.Fatalf("读新密码哈希失败: %v", err)
	}
	if after != before {
		t.Fatalf("已有账号的密码被下单流程改动了 —— 这是账户接管")
	}

	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.ID})
	if err != nil {
		t.Fatalf("读订单失败: %v", err)
	}
	if detail.Head.UserID == nil || *detail.Head.UserID != reg.UserID {
		t.Fatalf("订单应关联既有账号 %d，实际 %v", reg.UserID, detail.Head.UserID)
	}

	for _, c := range f.mail.calls {
		if c.TemplateKey == "guest_account" && c.To == email {
			t.Fatalf("已有账号不该收到初始密码邮件 —— 那等于把别人的密码发出来")
		}
	}
}

func TestOrderCreateProvisionsGuestProfileFromBilling(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	_, vid := f.addProduct(t, "账单建号商品", 30, 5)

	req := f.createBaseReq(vid, 1)
	req.CustomerEmail = "billing-guest@example.com"
	req.CustomerName = "下单客户"
	req.CustomerPhone = "13900001111"
	req.Shipping = orderdto.OrderAddress{
		Name: "收货张三", Phone: "13800002222", Country: "CN", Province: "江苏", City: "南京", District: "鼓楼区", Address: "中山路 1 号", Zip: "210000",
	}
	req.Billing = orderdto.OrderAddress{
		Name: "Jane Doe", Phone: "13600003333", Country: "US", Province: "NY", City: "New York", District: "Apt 4B", Address: "500 Fifth Ave", Zip: "10110",
	}

	res, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatalf("访客带账单地址下单失败: %v", err)
	}
	if !res.AccountMailed {
		t.Fatalf("新建访客账号发信成功后应回执 AccountMailed=true")
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: res.ID})
	if err != nil || detail.Head.UserID == nil {
		t.Fatalf("读订单或关联账号失败: err=%v userID=%v", err, detail)
	}

	var prof struct {
		FirstName string
		LastName  string
		Phone     string
		Country   string
		Province  string
		City      string
		Address   string
		Postcode  string
	}
	if err := f.db.Raw(
		"SELECT COALESCE(first_name,'') AS first_name, COALESCE(last_name,'') AS last_name, COALESCE(phone,'') AS phone, COALESCE(country,'') AS country, COALESCE(province,'') AS province, COALESCE(city,'') AS city, COALESCE(address,'') AS address, COALESCE(postcode,'') AS postcode FROM user_profiles WHERE user_id = ?",
		*detail.Head.UserID,
	).Scan(&prof).Error; err != nil {
		t.Fatalf("查询 user_profiles 失败: %v", err)
	}
	if prof.FirstName != "Jane" || prof.LastName != "Doe" ||
		prof.Phone != "13600003333" || prof.Country != "US" ||
		prof.Province != "NY" || prof.City != "New York" ||
		prof.Address != "Apt 4B 500 Fifth Ave" || prof.Postcode != "10110" {
		t.Fatalf("访客 user_profiles 未按账单地址落库: %+v", prof)
	}

	mail := f.mail.findTemplate("guest_account")
	if mail == nil || mail.To != "billing-guest@example.com" {
		t.Fatalf("未向账单访客发送 guest_account 邮件: %+v", mail)
	}
	if mail.Vars["name"] != "Jane Doe" {
		t.Fatalf("访客欢迎邮件称呼应优先使用账单姓名，实际 %v", mail.Vars["name"])
	}
}
