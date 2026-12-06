package sitehttps

import (
	"testing"

	"github.com/spf13/viper"
)

func newViper(t *testing.T, settings map[string]any) *viper.Viper {
	t.Helper()
	v := viper.New()
	for k, val := range settings {
		v.Set(k, val)
	}
	return v
}

func TestEnabledWithoutConfigIsFalse(t *testing.T) {
	t.Cleanup(ResetForTest)

	// 实现约定：没有配置时不假装知道运行模式，宁可不强制 HTTPS，
	// 也不在开发机上加一道连不上服务器的重定向。
	ResetForTest()
	if Enabled() {
		t.Fatal("配置未注入时不应强制 HTTPS")
	}
}

func TestEnabled(t *testing.T) {
	t.Cleanup(ResetForTest)

	tests := []struct {
		name     string
		settings map[string]any
		nilCfg   bool
		want     bool
	}{
		{

			// 实现约定：没有配置时不假装知道运行模式，宁可不强制 HTTPS，
			// 也不在开发机上加一道连不上服务器的重定向。
			name:   "配置未注入 → false（不强制 HTTPS）",
			nilCfg: true,
			want:   false,
		},
		{
			name:     "release 且未显式配置 → true",
			settings: map[string]any{"server.mode": "release"},
			want:     true,
		},
		{
			name:     "debug 且未显式配置 → false",
			settings: map[string]any{"server.mode": "debug"},
			want:     false,
		},
		{
			name:     "显式 true 覆盖 debug",
			settings: map[string]any{"server.mode": "debug", "server.site_https": true},
			want:     true,
		},
		{
			name:     "显式 false 覆盖 release",
			settings: map[string]any{"server.mode": "release", "server.site_https": false},
			want:     false,
		},
		{
			name:     "mode 大小写不敏感",
			settings: map[string]any{"server.mode": "Release"},
			want:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ResetForTest()
			if !tc.nilCfg {
				Init(newViper(t, tc.settings))
			}
			if got := Enabled(); got != tc.want {
				t.Fatalf("Enabled() = %v, want %v", got, tc.want)
			}
		})
	}
}
