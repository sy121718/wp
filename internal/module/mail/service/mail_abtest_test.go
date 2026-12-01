package mailservice

import (
	"testing"

	mailmodel "go_wp/internal/module/mail/model"
)

// TestABSampleBucketDeterministic 分桶必须确定性（同 contact 永远同桶）。
func TestABSampleBucketDeterministic(t *testing.T) {
	for _, id := range []uint64{1, 2, 999, 12345678} {
		a := ABSampleBucket(id)
		b := ABSampleBucket(id)
		if a != b {
			t.Fatalf("联系人 %d 分桶不稳定：%d vs %d", id, a, b)
		}
		if a < 0 || a > 99 {
			t.Fatalf("分桶应落在 0~99，实际 %d", a)
		}
	}
}

// TestABVariantForSample 样本比例外的联系人不参与测试。
func TestABVariantForSample(t *testing.T) {
	variants := []*mailmodel.MailCampaignVariantEntity{{Label: "A"}, {Label: "B"}}
	inSample, outSample := 0, 0
	for id := uint64(1); id <= 1000; id++ {
		if ABVariantFor(id, variants, 20) != nil {
			inSample++
		} else {
			outSample++
		}
	}
	if inSample == 0 || outSample == 0 {
		t.Fatalf("样本应同时产生样本内/外，实际 in=%d out=%d", inSample, outSample)
	}
	// 两个变体都应被分到。
	seen := map[string]bool{}
	for id := uint64(1); id <= 1000; id++ {
		if v := ABVariantFor(id, variants, 50); v != nil {
			seen[v.Label] = true
		}
	}
	if !seen["A"] || !seen["B"] {
		t.Fatalf("两个变体都应分到人：%v", seen)
	}
}

// TestABWinnerMetric 胜者按指标选择且并列取靠前。
func TestABWinnerMetric(t *testing.T) {
	vs := []*mailmodel.MailCampaignVariantEntity{
		{Label: "A", OpenCount: 10, ClickCount: 2},
		{Label: "B", OpenCount: 15, ClickCount: 1},
	}
	if w := ABWinner(vs, "open"); w.Label != "B" {
		t.Fatalf("按打开应选 B，实际 %s", w.Label)
	}
	if w := ABWinner(vs, "click"); w.Label != "A" {
		t.Fatalf("按点击应选 A，实际 %s", w.Label)
	}
	vs[1].OpenCount = 10
	if w := ABWinner(vs, "open"); w.Label != "A" {
		t.Fatalf("并列应取靠前 A，实际 %s", w.Label)
	}
}
