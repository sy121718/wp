package projectservice

import (
	"testing"

	json "go_wp/pkg/jsonx"
)

const siteSettingsScriptsSample = "<script>test()</script>"

func TestMergeSiteScripts(t *testing.T) {
	raw := json.RawMessage(`{"siteName":"旧站名","indexNowKey":"keep-me","unknownKey":"别家模块写的"}`)
	got, err := mergeSiteScripts(raw, siteSettingsScriptsSample, "")
	if err != nil {
		t.Fatalf("mergeSiteScripts: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(got, &obj); err != nil {
		t.Fatalf("合并结果不是 JSON 对象: %v", err)
	}
	var head string
	if err := json.Unmarshal(obj["headScripts"], &head); err != nil {
		t.Fatalf("headScripts 未写入: %v", err)
	}
	if head != siteSettingsScriptsSample {
		t.Errorf("headScripts 存的值被改写: %q", head)
	}
	if _, ok := obj["bodyScripts"]; ok {
		t.Errorf("空的 Body 代码应当删除该键（清空 = 停止注入），实际留下了空值")
	}
	if _, ok := obj["unknownKey"]; !ok {
		t.Errorf("本页不认识的键被整份覆盖删掉了 —— 那种丢失在页面上看不出来")
	}
	if _, ok := obj["indexNowKey"]; !ok {
		t.Errorf("本页管的其它键被误删")
	}
}
func TestScriptSettingsRejectNull(t *testing.T) {
	if _, err := mergeSiteScripts([]byte("null"), siteSettingsScriptsSample, ""); err != ErrInvalidSettings {
		t.Fatalf("脚本保存不应覆盖空对象 %v", err)
	}
	if _, err := generalSettings([]byte("null"), []byte("{}")); err != ErrInvalidSettings {
		t.Fatalf("普通更新不应覆盖空对象 %v", err)
	}
	if _, err := generalSettings(nil, []byte("null")); err != ErrInvalidSettings {
		t.Fatalf("创建不应接受空对象 %v", err)
	}
}
