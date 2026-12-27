package core

import (
	"strings"
	"testing"
)

type articlePickerProps struct {
	ArticleIDs string `json:"articleIds" ct:"articlepicker,label=指定文章"`
}

type articlePickerParamProps struct {
	ArticleIDs string `json:"articleIds" ct:"articlepicker,article"`
}

// articlepicker 的值就是普通字符串（逗号分隔 uuid），后端只保证类型与无参数，
// 候选集由检查器按标题现搜 —— 解析层不能把它塞进 Options。
func TestParseArticlePicker(t *testing.T) {
	controls, err := ParseControls(&articlePickerProps{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	ctl := findControl(t, controls, "articleIds")
	if ctl.Kind != ControlArticlePicker {
		t.Fatalf("kind 解析错误: %q", ctl.Kind)
	}
	if ctl.Label != "指定文章" {
		t.Errorf("label 应取 ct tag 的中文: %q", ctl.Label)
	}
	if len(ctl.Options) != 0 {
		t.Errorf("articlepicker 不应带选项: %+v", ctl.Options)
	}
	if ctl.Section != "content" {
		t.Errorf("未声明 sec 时应归 content: %q", ctl.Section)
	}
}

func TestParseArticlePickerRejectsParams(t *testing.T) {
	_, err := ParseControls(&articlePickerParamProps{})
	if err == nil {
		t.Fatal("articlepicker 带参数应报错")
	}
	if !strings.Contains(err.Error(), "articlepicker") {
		t.Errorf("错误信息应指名控件类型: %v", err)
	}
}

func TestPickerControlsRejectInvalidDeclarations(t *testing.T) {
	for _, props := range []any{
		&struct {
			IDs int `json:"ids" ct:"productpicker"`
		}{},
		&struct {
			IDs string `json:"ids" ct:"productpicker,product"`
		}{},
		&struct {
			IDs int `json:"ids" ct:"articlepicker"`
		}{},
	} {
		if _, err := ParseControls(props); err == nil || !strings.Contains(err.Error(), "picker") {
			t.Errorf("应拒绝错误的选择器声明 %T，实际 %v", props, err)
		}
	}
}
