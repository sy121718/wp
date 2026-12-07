package sitehttps

import "testing"

func boolPtr(v bool) *bool { return &v }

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
		name   string
		cfg    Config
		nilCfg bool
		want   bool
	}{
		{
			name:   "配置未注入 → false（不强制 HTTPS）",
			nilCfg: true,
			want:   false,
		},
		{
			name: "release 且未显式配置 → true",
			cfg:  Config{Mode: "release"},
			want: true,
		},
		{
			name: "debug 且未显式配置 → false",
			cfg:  Config{Mode: "debug"},
			want: false,
		},
		{
			name: "显式 true 覆盖 debug",
			cfg:  Config{Mode: "debug", Enabled: boolPtr(true)},
			want: true,
		},
		{
			name: "显式 false 覆盖 release",
			cfg:  Config{Mode: "release", Enabled: boolPtr(false)},
			want: false,
		},
		{
			name: "mode 大小写不敏感",
			cfg:  Config{Mode: "Release"},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ResetForTest()
			if !tc.nilCfg {
				Init(tc.cfg)
			}
			if got := Enabled(); got != tc.want {
				t.Fatalf("Enabled() = %v, want %v", got, tc.want)
			}
		})
	}
}
