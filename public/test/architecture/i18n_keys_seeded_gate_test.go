package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 只检查真实取词位置：同一行的能力标识不能遮住词条，普通属性也不是取词入口。
func TestI18nKeysSeededGateRecognisesCapabilityIdents(t *testing.T) {
	script := filepath.Join(repoRoot(t), "scripts", "check-i18n-keys-seeded.sh")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("找不到门禁脚本 %s：%v", script, err)
	}

	root := t.TempDir()
	writeGateFixture(t, filepath.Join(root, "internal", "templates", "probe.html"), `<!doctype html>
<form data-write-handler="admin.probe.capOnly"></form>
<form data-write-handler="admin.probe.capOnSameLine">{{tr("probeSameLine", "x")}}</form>
<form data-write-extra="admin.probe.extraNotCapability"></form>
<div data-filter-input data-row-add></div>
<p>{{tr("probeAlsoReal", "y")}}</p>
`)
	writeGateFixture(t, filepath.Join(root, "internal", "templates", "probe.js"), `
ui.writeBase.registerResultHandler("admin.probe.capDoubleQuoted", function () {});
ui.writeBase.registerResultHandler('admin.probe.capSingleQuoted', function () {});
ui.writeBase.registerResultHandler("probeAlsoReal", function () {});
ui.writeBase.registerPayloadBuilder('admin.probe.builderOnly', function () { return {}; });
`)
	// seed 侧：只给一条无关词条，四条能力标识都**不该**被视为词条。
	// 词条出厂源是 public/lang/{lang}/<module>.json（go:embed 进 pkg/i18n）。
	writeGateFixture(t, filepath.Join(root, "public", "lang", "zh-CN", "probe.json"), `{
  "module": "probe",
  "lang": "zh-CN",
  "entries": [
    {
      "key": "probeUnrelated",
      "value": "无关",
      "scope": "admin_ui",
      "httpCode": 200,
      "category": "ui",
      "remark": "门禁夹具"
    }
  ]
}
`)

	listFile := filepath.Join(t.TempDir(), "missing.txt")
	cmd := exec.Command("bash", script)
	cmd.Env = append(os.Environ(),
		"GOWP_ROOT="+root,
		"I18N_KEYS_LIST="+listFile,
		"I18N_KEYS_UNPAIRED="+filepath.Join(t.TempDir(), "unpaired.txt"),
	)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "短词条校验失败") {
		t.Fatalf("门禁未因缺失词条失败：%v\n%s", err, out)
	}

	missing := readGateList(t, listFile)

	assertGateHas(t, missing, "probeSameLine")
	assertGateHas(t, missing, "probeAlsoReal")
	if len(missing) != 2 {
		t.Fatalf("只应报两个真实取词缺失，实际 %v", keysOfGateList(missing))
	}
}

func writeGateFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录 %s 失败：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("写夹具 %s 失败：%v", path, err)
	}
}

// readGateList 读门禁写出的缺失清单。格式是 "<key>\t(<文件>)" 每行一条。
func readGateList(t *testing.T, path string) map[string]struct{} {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]struct{}{}
		}
		t.Fatalf("读缺失清单 %s 失败：%v", path, err)
	}
	out := map[string]struct{}{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, _, _ := strings.Cut(line, "\t")
		out[strings.TrimSpace(key)] = struct{}{}
	}
	return out
}

func assertGateHas(t *testing.T, got map[string]struct{}, want string) {
	t.Helper()
	if _, ok := got[want]; !ok {
		t.Errorf("应报缺失 %q，实际清单：%v", want, keysOfGateList(got))
	}
}

func keysOfGateList(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
