package core

import (
	"strings"
	"testing"
)

type showIfProps struct {
	Action string `json:"action" ct:"select,a=甲,b=乙,default=a"`
	Link   string `json:"link" ct:"url,showif=action:a|b"`
	Both   string `json:"both" ct:"string,showif=action:a,showif=flag:on"`
	Flag   string `json:"flag" ct:"select,on=开,off=关"`
}

type showIfSub struct {
	Mode  string `json:"mode" ct:"select,on=开,off=关,default=off"`
	Child string `json:"child" ct:"string,showif=mode:on"`
}

type showIfGroupProps struct {
	Outer string    `json:"outer" ct:"select,x=甲,y=乙"`
	Sub   showIfSub `json:"sub" ct:"group"`
}

func findControl(t *testing.T, controls []Control, key string) Control {
	t.Helper()
	for _, c := range controls {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("控件 %q 不存在", key)
	return Control{}
}

func TestParseShowIf(t *testing.T) {
	controls, err := ParseControls(&showIfProps{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	link := findControl(t, controls, "link")
	if len(link.ShowIf) != 1 || link.ShowIf[0].Key != "action" {
		t.Fatalf("link 的条件解析错误: %+v", link.ShowIf)
	}
	if len(link.ShowIf[0].Values) != 2 || link.ShowIf[0].Values[0] != "a" || link.ShowIf[0].Values[1] != "b" {
		t.Errorf("取值应按 | 拆分: %v", link.ShowIf[0].Values)
	}
	// 同一控件写多个 showif 段落 = 且。
	both := findControl(t, controls, "both")
	if len(both.ShowIf) != 2 || both.ShowIf[0].Key != "action" || both.ShowIf[1].Key != "flag" {
		t.Fatalf("多段 showif 应叠加为且: %+v", both.ShowIf)
	}
	if got := ShowIfExpr(both.ShowIf); got != "action:a;flag:on" {
		t.Errorf("ShowIfExpr 回写错误: %q", got)
	}
}

// 组内字段引用同组字段时，引用 key 必须跟着控件 key 一起加前缀。
func TestParseShowIfGroupPrefix(t *testing.T) {
	controls, err := ParseControls(&showIfGroupProps{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	child := findControl(t, controls, "sub.child")
	if len(child.ShowIf) != 1 || child.ShowIf[0].Key != "sub.mode" {
		t.Fatalf("组内引用未加前缀: %+v", child.ShowIf)
	}
	if !ShowIfVisible(child.ShowIf, map[string]string{"sub.mode": "on"}) {
		t.Error("mode=on 时应显示")
	}
	if ShowIfVisible(child.ShowIf, map[string]string{"sub.mode": "off"}) {
		t.Error("mode=off 时不该显示")
	}
}

func TestParseShowIfRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		prop any
		want string
	}{
		{
			name: "引用不存在的字段",
			prop: &struct {
				A string `json:"a" ct:"string,showif=ghost:x"`
			}{},
			want: "不存在的字段",
		},
		{
			name: "引用自身",
			prop: &struct {
				A string `json:"a" ct:"select,x=甲,default=x,showif=a:x"`
			}{},
			want: "不能引用自身",
		},
		{
			name: "取值不在 select 选项内",
			prop: &struct {
				Mode string `json:"mode" ct:"select,on=开,off=关"`
				A    string `json:"a" ct:"string,showif=mode:开启"`
			}{},
			want: "不在字段 mode 的选项内",
		},
		{
			name: "缺少冒号",
			prop: &struct {
				A string `json:"a" ct:"string,showif=action"`
			}{},
			want: "showif 语法",
		},
		{
			name: "缺少取值",
			prop: &struct {
				Action string `json:"action" ct:"select,a=甲,default=a"`
				A      string `json:"a" ct:"string,showif=action:"`
			}{},
			want: "缺少取值",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseControls(tc.prop); err == nil {
				t.Fatal("应报错")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误信息应包含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

func TestShowIfVisible(t *testing.T) {
	conds := []ShowIfCondition{{Key: "action", Values: []string{"a", "b"}}, {Key: "flag", Values: []string{"on"}}}
	for _, tc := range []struct {
		name string
		vals map[string]string
		want bool
	}{
		{"全命中", map[string]string{"action": "a", "flag": "on"}, true},
		{"组内任一取值即命中", map[string]string{"action": "b", "flag": "on"}, true},
		{"一条不命中即隐藏", map[string]string{"action": "a", "flag": "off"}, false},
		{"缺失值按空串处理", map[string]string{"flag": "on"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShowIfVisible(conds, tc.vals); got != tc.want {
				t.Errorf("ShowIfVisible = %v，期望 %v", got, tc.want)
			}
		})
	}
	// 没有判据 = 无条件显示。
	if !ShowIfVisible(nil, nil) {
		t.Error("无条件控件应始终显示")
	}
	// * 通配符：非空且非 0 / false 时命中。
	wild := []ShowIfCondition{{Key: "linkUrl", Values: []string{"*"}}}
	if !ShowIfVisible(wild, map[string]string{"linkUrl": "https://example.com"}) {
		t.Error("* 通配在有链接时应显示")
	}
	for _, empty := range []string{"", " ", "0", "false"} {
		if ShowIfVisible(wild, map[string]string{"linkUrl": empty}) {
			t.Errorf("* 通配在 %q 时不应显示", empty)
		}
	}
}

func TestParseRatio(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"16 / 9", 16, 9, true},
		{"16:9", 16, 9, true},
		{"16/9", 16, 9, true},
		{"10 10", 10, 10, true},
		{" 4 : 3 ", 4, 3, true},
		{"", 0, 0, false},
		{"很有比例", 0, 0, false},
		{"0/9", 0, 0, false},
		{"9/0", 0, 0, false},
		{"20000/9", 20000, 9, true}, // 上限由 validateControlValue 判，解析层只管形状
		{"1616", 0, 0, false},
	} {
		w, h, ok := ParseRatio(tc.in)
		if ok != tc.ok || (ok && (w != tc.w || h != tc.h)) {
			t.Errorf("ParseRatio(%q) = %d,%d,%v；期望 %d,%d,%v", tc.in, w, h, ok, tc.w, tc.h, tc.ok)
		}
	}
	if got := FormatRatio(16, 9); got != "16 / 9" {
		t.Errorf("FormatRatio = %q", got)
	}
}

func TestRatioControlValidation(t *testing.T) {
	type ratioProps struct {
		Value string `json:"value" ct:"ratio,maxlen=30"`
	}
	for _, tc := range []struct {
		name  string
		value string
		ok    bool
	}{
		{"空值放行", "", true},
		{"标准写法", "16 / 9", true},
		{"旧写法", "10 10", true},
		{"非数字", "宽高", false},
		{"零边", "0 / 9", false},
		{"超上限", "10001 / 9", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSpec(&ratioProps{Value: tc.value}, "n1")
			if tc.ok && err != nil {
				t.Fatalf("%q 应通过，实际: %v", tc.value, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("%q 应被拒绝", tc.value)
			}
		})
	}
}
