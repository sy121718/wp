package orderenums

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrderStatusLabelKeyAndFallback(t *testing.T) {
	cases := []struct {
		status, key, fallbackOut string
	}{
		{"pending", "ordPending", "待付款"},
		{"paid", "ordProcessing", "待处理"},
		{"ready_to_ship", "ordReadyShip", "待出库"},
		{"partial_shipped", "ordPartShip", "部分发货"},
		{"shipped", "ordSiteShipped", "已发货"},
		{"reshipping", "ordReshipping", "补发中"},
		{"completed", "ordCompleted", "完结"},
		{"returned", "ordReturned", "退货"},
		{"refunded", "ordSiteRefund", "退款"},
		{"cancelled", "ordCanceled", "取消"},
		{"failed", "ordFailed", "失败"},

		{"", "", "—"},

		{"zzbogus", "", "zzbogus"},
	}
	for _, tc := range cases {
		key, fallback := OrderStatusLabel(tc.status)
		if key != tc.key || fallback != tc.fallbackOut {
			t.Errorf("OrderStatusLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.status, key, fallback, tc.key, tc.fallbackOut)
		}
	}
}

func TestReturnStatusLabelKeyAndFallback(t *testing.T) {
	cases := []struct {
		status, key, fallbackOut string
	}{
		{"requested", ReturnStatusKeyRequested, "待审核"},
		{"approved", ReturnStatusKeyApproved, "待收货"},
		{"received", ReturnStatusKeyReceived, "待退款"},
		{"completed", ReturnStatusKeyCompleted, "已完成"},
		{"rejected", ReturnStatusKeyRejected, "已拒绝"},
		{"cancelled", ReturnStatusKeyCancelled, "已撤销"},
		{"", "", "—"},
		{"zzbogus", "", "zzbogus"},
	}
	for _, tc := range cases {
		key, fallback := ReturnStatusLabel(tc.status)
		if key != tc.key || fallback != tc.fallbackOut {
			t.Errorf("ReturnStatusLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.status, key, fallback, tc.key, tc.fallbackOut)
		}
	}
}

func TestCreatedViaLabelKeyAndFallback(t *testing.T) {
	cases := []struct {
		via, key, fallbackOut string
	}{
		{"checkout", "ordViaCheckout", "访客结算"},
		{"admin", "ordViaAdmin", "后台自建"},
		{"api", "ordViaApi", "接口"},
		{"", "", "—"},
		{"zzbogus", "", "zzbogus"},
	}
	for _, tc := range cases {
		key, fallback := CreatedViaLabel(tc.via)
		if key != tc.key || fallback != tc.fallbackOut {
			t.Errorf("CreatedViaLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.via, key, fallback, tc.key, tc.fallbackOut)
		}
	}
}

func TestCouponStateLabelKeyAndFallback(t *testing.T) {
	cases := []struct {
		state, key, fallbackOut string
	}{
		{CouponStateEnabled, "cpnStatusOn", "生效中"},
		{CouponStateDisabled, "cpnStatusOff", "已停用"},
		{CouponStateExpired, "cpnStatusExp", "已过期"},
		{CouponStateNotStarted, "cpnNotStarted", "未开始"},
		{CouponStateExhausted, "cpnStatusUsedUp", "已用完"},
		{"", "", "—"},
		{"zzbogus", "", "zzbogus"},
	}
	for _, tc := range cases {
		key, fallback := CouponStateLabel(tc.state)
		if key != tc.key || fallback != tc.fallbackOut {
			t.Errorf("CouponStateLabel(%q) = (%q, %q)，期望 (%q, %q)",
				tc.state, key, fallback, tc.key, tc.fallbackOut)
		}
	}
}

func TestLabelKeysAreDistinct(t *testing.T) {
	seen := map[string]string{}
	record := func(label, key string) {
		if key == "" {
			return
		}
		if prev, ok := seen[key]; ok {
			t.Errorf("key %q 同时属于 %s 与 %s", key, prev, label)
		}
		seen[key] = label
	}
	for _, s := range []string{"pending", "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping", "completed", "returned", "cancelled", "refunded", "failed"} {
		if k, _ := OrderStatusLabel(s); k != "" {
			record("order:"+s, k)
		}
	}
	for _, s := range []string{"requested", "approved", "received", "completed", "rejected", "cancelled"} {
		if k, _ := ReturnStatusLabel(s); k != "" {
			record("return:"+s, k)
		}
	}
	for _, s := range []string{CouponStateEnabled, CouponStateDisabled, CouponStateExpired, CouponStateNotStarted, CouponStateExhausted} {
		if k, _ := CouponStateLabel(s); k != "" {
			record("coupon:"+s, k)
		}
	}
}

func TestLabelKeysExistInSeeds(t *testing.T) {
	// 词条默认源的唯一维护源是 public/lang/{zh-CN,en-US}/<module>.json（go:embed 装载），
	// schema 目录已不再承载 sys_i18n 数据。
	var files []string
	for _, lang := range []string{"zh-CN", "en-US"} {
		dir := filepath.Join("..", "..", "..", "..", "public", "lang", lang)
		matched, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil || len(matched) == 0 {
			t.Fatalf("找不到词条目录 %s：%v", dir, err)
		}
		files = append(files, matched...)
	}
	blob := strings.Builder{}
	for _, f := range files {
		b, rerr := os.ReadFile(f)
		if rerr != nil {
			t.Fatalf("读取 %s 失败：%v", f, rerr)
		}
		blob.Write(b)
	}
	all := blob.String()

	keys := make([]string, 0, 24)
	for _, s := range []string{"pending", "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping", "completed", "returned", "cancelled", "refunded", "failed", ""} {
		if k, _ := OrderStatusLabel(s); k != "" {
			keys = append(keys, k)
		}
	}
	for _, s := range []string{"requested", "approved", "received", "completed", "rejected", "cancelled", ""} {
		if k, _ := ReturnStatusLabel(s); k != "" {
			keys = append(keys, k)
		}
	}
	for _, s := range []string{CouponStateEnabled, CouponStateDisabled, CouponStateExpired, CouponStateNotStarted, CouponStateExhausted, ""} {
		if k, _ := CouponStateLabel(s); k != "" {
			keys = append(keys, k)
		}
	}

	for _, k := range keys {
		if !strings.Contains(all, k) {
			t.Errorf("词条 key %q 在 seed 文本里找不到（拼错时取词静默回落中文兜底，页面看不出异常）", k)
		}
	}
}
