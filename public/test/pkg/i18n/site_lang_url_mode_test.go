package i18n_test

import (
	"context"
	"testing"

	"go_wp/pkg/i18n"
	"go_wp/public/test/support"
)

func TestSiteLangURLModeDefaults(t *testing.T) {
	support.NewI18nTestDB(t)
	if err := i18n.Init(i18n.Config{}); err != nil {
		t.Fatalf("初始化词库失败：%v", err)
	}
	if got := i18n.DefaultSiteLangURLMode(); got != i18n.SiteLangURLModeDefaultPlain {
		t.Fatalf("未配置时全局默认方案应为 default_plain，实际 %q", got)
	}
	if !i18n.SiteLangURLsSeparated(i18n.SiteLangURLModeDefaultPlain) {
		t.Fatal("default_plain 应按语言分离访问路径")
	}
	if i18n.SiteLangURLPrefixDefault(i18n.SiteLangURLModeDefaultPlain) {
		t.Fatal("default_plain 下默认语言不应带前缀")
	}
}

func TestSiteLangURLModeFromValueLoader(t *testing.T) {
	t.Cleanup(func() {
		if err := i18n.Close(); err != nil {
			t.Errorf("关闭词库失败：%v", err)
		}
	})

	cases := []struct {
		raw           string
		wantMode      i18n.SiteLangURLMode
		wantSeparated bool
		wantPrefixDef bool
	}{
		{"default_plain", i18n.SiteLangURLModeDefaultPlain, true, false},
		{"all_prefix", i18n.SiteLangURLModeAllPrefix, true, true},
		{"off", i18n.SiteLangURLModeOff, false, false},
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			raw := c.raw
			i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) {
				return i18n.RuntimeValues{SiteLangURLMode: raw}, nil
			})
			if got := i18n.DefaultSiteLangURLMode(); got != c.wantMode {
				t.Fatalf("方案 = %q，期望 %q", got, c.wantMode)
			}
			if got := i18n.SiteLangURLsSeparated(i18n.DefaultSiteLangURLMode()); got != c.wantSeparated {
				t.Fatalf("Separated = %v，期望 %v", got, c.wantSeparated)
			}
			if got := i18n.SiteLangURLPrefixDefault(i18n.DefaultSiteLangURLMode()); got != c.wantPrefixDef {
				t.Fatalf("PrefixDefault = %v，期望 %v", got, c.wantPrefixDef)
			}
		})
	}
}

func TestSiteLangURLModeInvalidFallsBack(t *testing.T) {
	t.Cleanup(func() {
		if err := i18n.Close(); err != nil {
			t.Errorf("关闭词库失败：%v", err)
		}
	})

	i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) {
		return i18n.RuntimeValues{SiteLangURLMode: "prefix_everything"}, nil
	})
	if got := i18n.DefaultSiteLangURLMode(); got != i18n.SiteLangURLModeDefaultPlain {
		t.Fatalf("非法取值应回退 default_plain，实际 %q", got)
	}
}
