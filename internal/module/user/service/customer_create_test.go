package userservice

import (
	"strings"
	"testing"
)

// 后台建号时用户名缺省从邮箱前缀派生：只保留字母数字与 . _ -，
// 太短补前缀、太长截断 —— 派生结果必须能直接过注册期同一套长度校验。
func TestCustomerUsernameFromEmail(t *testing.T) {
	cases := map[string]string{
		"alice@example.com":                      "alice",
		"bob.smith@mail.co":                      "bob.smith",
		"li_lei-01@example.cn":                   "li_lei-01",
		"李雷@example.com":                         "cust",
		"a@example.com":                          "custa",
		"no-at-sign":                             "no-at-sign",
		strings.Repeat("z", 40) + "@example.com": strings.Repeat("z", 32),
	}
	for email, want := range cases {
		if got := customerUsernameFromEmail(email); got != want {
			t.Errorf("customerUsernameFromEmail(%q) = %q, want %q", email, got, want)
		}
	}
}

// 生成口令：16 位、只含易辨识字符集里的字符、两次调用不相同（随机源真的在用）。
func TestRandomCustomerPassword(t *testing.T) {
	first, err := randomCustomerPassword()
	if err != nil {
		t.Fatalf("生成口令失败：%v", err)
	}
	if len(first) != 16 {
		t.Fatalf("口令长度 = %d，期望 16", len(first))
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	for _, r := range first {
		if !strings.ContainsRune(alphabet, r) {
			t.Fatalf("口令含集合外字符 %q：%s", r, first)
		}
	}
	second, err := randomCustomerPassword()
	if err != nil {
		t.Fatalf("生成口令失败：%v", err)
	}
	if first == second {
		t.Fatalf("两次生成相同口令，随机源可疑：%s", first)
	}
}

// metadata 只在真的填了手机号 / 备注时才落库，空值不写空对象。
func TestCustomerMetadataDropsEmptyValues(t *testing.T) {
	if meta := customerMetadata("", "  "); meta != nil {
		t.Fatalf("空输入不该产出 metadata，实际 %#v", meta)
	}
	meta := customerMetadata(" 13800000000 ", " 大客户 ")
	if meta["phone"] != "13800000000" || meta["remark"] != "大客户" {
		t.Fatalf("metadata = %#v", meta)
	}
}
