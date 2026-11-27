package countdown

import (
	"strings"
	"testing"
	"time"

	"go_wp/pkg/builder/core"
)

// 用户实测：在时间文本框里多打了一个尾空格，整页预览就 422。
// 这组用例把「归一 vs 拒绝」的边界钉住：空白可容忍，真写错的值仍然报错。
func TestParseTargetDateToleratesWhitespaceAndVariants(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
		want string // 期望的 UTC 时刻（RFC3339），ok=false 时忽略
	}{
		{"RFC3339", "2026-01-01T00:00:00Z", true, "2026-01-01T00:00:00Z"},
		{"RFC3339 带时区", "2026-01-01T00:00:00+08:00", true, "2025-12-31T16:00:00Z"},
		{"ISO 无秒", "2026-01-01T15:04", true, "2026-01-01T15:04:00Z"},
		{"ISO 无时区", "2026-01-01T15:04:05", true, "2026-01-01T15:04:05Z"},
		{"空格分隔带秒", "2026-01-01 15:04:05", true, "2026-01-01T15:04:05Z"},
		{"空格分隔无秒", "2026-01-01 15:04", true, "2026-01-01T15:04:00Z"},
		{"只有日期", "2026-01-01", true, "2026-01-01T00:00:00Z"},
		{"尾空格（422 现场）", "2030-01-01 00:00:00 ", true, "2030-01-01T00:00:00Z"},
		{"首空格", " 2030-01-01 00:00:00", true, "2030-01-01T00:00:00Z"},
		{"首尾空格", "  2030-01-01 00:00:00  ", true, "2030-01-01T00:00:00Z"},
		{"换行包裹", "\n2030-01-01 00:00:00\n", true, "2030-01-01T00:00:00Z"},
		{"制表符包裹", "\t2030-01-01 00:00:00\t", true, "2030-01-01T00:00:00Z"},
		{"空串", "", false, ""},
		{"全是空白", "   \n\t ", false, ""},
		{"乱写", "not-a-date", false, ""},
		{"月份越界", "2026-13-01", false, ""},
		{"缺日期", "00:00:00", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseTargetDate(tt.in)
			if ok != tt.ok {
				t.Fatalf("parseTargetDate(%q) ok=%v, want=%v", tt.in, ok, tt.ok)
			}
			if !ok {
				return
			}
			if s := got.UTC().Format(time.RFC3339); s != tt.want {
				t.Fatalf("parseTargetDate(%q) = %s, want %s", tt.in, s, tt.want)
			}
		})
	}
}

// 报错原文的 %q 是诊断优势：引号内那个尾空格必须能看出来，所以错误信息保留原值。
func TestValidateExtraAcceptsTrailingSpaceAndKeepsQuotedError(t *testing.T) {
	if err := validateExtra(&Props{TargetDate: "2030-01-01 00:00:00 "}, "n1"); err != nil {
		t.Fatalf("尾空格应被容忍，实际报错: %v", err)
	}
	err := validateExtra(&Props{TargetDate: "2030-01-01 00:00:00  extra"}, "n1")
	if err == nil {
		t.Fatal("非法值应报错")
	}
	if !strings.Contains(err.Error(), "\"2030-01-01 00:00:00  extra\"") {
		t.Fatalf("错误信息应保留带引号的原值，实际: %v", err)
	}
}

// 目标时间必须是 datetime 控件：文本控件在前端渲染成多行文本框，正是 422 的来源。
func TestTargetDateUsesDateTimeControl(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	for _, c := range controls {
		if c.Key == "targetDate" {
			if c.Kind != core.ControlDateTime {
				t.Fatalf("targetDate 控件类型 = %q，应为 %q", c.Kind, core.ControlDateTime)
			}
			return
		}
	}
	t.Fatal("未找到 targetDate 控件")
}

// 发布目标保留作者录入的瞬时时刻与小数精度。
func TestBuildViewPreservesFractionalInstant(t *testing.T) {
	if got := BuildView(&Props{TargetDate: "2030-01-03T11:04:05.123+08:00"}).TargetData; got != "2030-01-03T03:04:05.123Z" {
		t.Fatalf("发布目标丢失精度: %s", got)
	}
}

func TestStorageFormatUnchanged(t *testing.T) {
	const stored = "2030-01-01 00:00:00"
	p := &Props{TargetDate: stored, ShowDays: true}
	if err := validateExtra(p, "n1"); err != nil {
		t.Fatalf("默认存储格式必须合法: %v", err)
	}
	if p.TargetDate != stored {
		t.Fatalf("校验不得改写存储值: %q", p.TargetDate)
	}
	if got := BuildView(p).TargetData; got != "2030-01-01T00:00:00Z" {
		t.Fatalf("BuildView 应输出 UTC 时刻，实际 %q", got)
	}
}
