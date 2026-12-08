package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStrictDecodeRejectsUnknownKey 验证未知键在加载期直接报错并指出键名：
// 旧实现用 yaml.Unmarshal 静默忽略，写错键名的整段配置会无声失效。
func TestStrictDecodeRejectsUnknownKey(t *testing.T) {
	isolateEnvOverrides(t)

	const typoYAML = `server:
  prot: 8080
`
	cfg, err := LoadBytes([]byte(typoYAML))
	if err == nil {
		t.Fatalf("未知键 server.prot 未被拒绝，解析结果: %+v", cfg)
	}
	if !strings.Contains(err.Error(), "server.prot") {
		t.Fatalf("错误文案未给出完整键路径 server.prot: %v", err)
	}
	if !strings.Contains(err.Error(), "解析 YAML 配置失败") {
		t.Fatalf("错误文案未保留统一包装口径: %v", err)
	}
	t.Logf("未知键错误文案: %v", err)
}

// TestStrictDecodeRejectsUnknownNestedKey 验证嵌套结构体的未知键同样被拒绝（逐层严格）。
func TestStrictDecodeRejectsUnknownNestedKey(t *testing.T) {
	isolateEnvOverrides(t)

	const nestedTypoYAML = `log:
  capture:
    sql_query: true
`
	if _, err := LoadBytes([]byte(nestedTypoYAML)); err == nil {
		t.Fatal("嵌套未知键 log.capture.sql_query 未被拒绝")
	} else if !strings.Contains(err.Error(), "log.capture.sql_query") {
		t.Fatalf("错误文案未给出完整键路径 log.capture.sql_query: %v", err)
	}
}

// TestStrictDecodeEmptyInputIsEmptyConfig 验证空输入与只有注释的文件等价于「空配置」：
// 不报错、得到零值 raw（与严格模式改造前的行为一致）。
func TestStrictDecodeEmptyInputIsEmptyConfig(t *testing.T) {
	isolateEnvOverrides(t)

	for name, data := range map[string][]byte{
		"nil":  nil,
		"空字节":  {},
		"仅有注释": []byte("# 只有注释\n# 依然视为空配置\n"),
	} {
		cfg, err := LoadBytes(data)
		if err != nil {
			t.Fatalf("%s: 空配置不应报错: %v", name, err)
		}
		if cfg.Database.Host != "" || cfg.Redis.Host != "" {
			t.Fatalf("%s: 空配置应得零值，实际 database.host=%q redis.host=%q", name, cfg.Database.Host, cfg.Redis.Host)
		}
		// 缺省值仍按既有逻辑填充，空配置不是「全零 Config」。
		if cfg.Server.Port != 8080 || cfg.Server.Mode != "debug" {
			t.Fatalf("%s: 缺省值未生效: port=%d mode=%q", name, cfg.Server.Port, cfg.Server.Mode)
		}
	}
}

// TestStrictDecodeRepoConfigFiles 验证仓库自带的两份配置文件每个键都能在结构体里找到对应 yaml tag。
// 用 LoadBytes（而非 config.Init）读取，避免污染包级 snapshot 与 sync.Once。
func TestStrictDecodeRepoConfigFiles(t *testing.T) {
	isolateEnvOverrides(t)

	for _, name := range []string{"config.yaml", "config.yaml.example"} {
		path := filepath.Join("..", name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", path, err)
		}
		cfg, err := LoadBytes(data)
		if err != nil {
			t.Fatalf("%s 在严格模式下加载失败: %v", name, err)
		}
		if cfg.Server.Port == 0 {
			t.Fatalf("%s 未解析出 server.port", name)
		}
	}
}
