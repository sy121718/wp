package publish

import "testing"

func zhEnRule() LangURLRule {
	return NewLangURLRule(true, false, "zh-CN", map[string]string{"zh-CN": "zh", "en-US": "en"})
}

func TestSlugPolicyValidate(t *testing.T) {
	policy := SlugPolicy{Rule: zhEnRule(), Langs: []string{"zh-CN", "en-US"}}
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "普通片段", raw: "about-us", want: "about-us"},
		{name: "大写归一", raw: "About-Us", want: "about-us"},
		{name: "首尾斜杠归一", raw: "/about/", want: "about"},
		{name: "连续斜杠折叠", raw: "news//2026", want: "news/2026"},
		{name: "下划线允许", raw: "team_page", want: "team_page"},
		{name: "空", raw: "   ", wantErr: true},
		{name: "保留前缀", raw: "admin", wantErr: true},
		{name: "保留前缀子段", raw: "api/v1", wantErr: true},
		{name: "语言短码", raw: "en", wantErr: true},
		{name: "非法字符", raw: "关于我们", wantErr: true},
		{name: "超长段", raw: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", wantErr: true},
	}
	for _, c := range cases {
		got, err := policy.Validate(c.raw)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%s: 期望报错，实际 %q", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: 意外报错 %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("%s: 期望 %q，实际 %q", c.name, c.want, got)
		}
	}
}

func TestURLResolverResolveBySiteLangMode(t *testing.T) {
	slugs := map[string]string{"en-US": "/about-us"}
	resolver := NewURLResolver(zhEnRule(), "zh-CN", slugs)

	zh, err := resolver.Resolve("zh-CN", "/about")
	if err != nil || zh != "/about" {
		t.Fatalf("默认语言应无前缀且回退主语言 slug: %q %v", zh, err)
	}
	en, err := resolver.Resolve("en-US", "/about")
	if err != nil || en != "/en/about-us" {
		t.Fatalf("覆写语种应使用自己的 slug 并加语言前缀: %q %v", en, err)
	}
	if !resolver.IsTranslated("en-US") || resolver.IsTranslated("ja") {
		t.Fatal("IsTranslated 只对覆写语种为真")
	}

	allPrefix := NewURLResolver(NewLangURLRule(true, true, "zh-CN", map[string]string{"zh-CN": "zh", "en-US": "en"}), "zh-CN", nil)
	zhPrefix, err := allPrefix.Resolve("zh-CN", "/about")
	if err != nil || zhPrefix != "/zh/about" {
		t.Fatalf("all_prefix 下默认语言也要加前缀: %q %v", zhPrefix, err)
	}

	plain := NewURLResolver(NewLangURLRule(false, false, "zh-CN", nil), "zh-CN", nil)
	one, err := plain.Resolve("en-US", "/about")
	if err != nil || one != "/about" {
		t.Fatalf("不分语种路径时所有语言共用同一路径: %q %v", one, err)
	}
}

func TestURLResolverAlternativesPutsDefaultFirst(t *testing.T) {
	resolver := NewURLResolver(zhEnRule(), "zh-CN", map[string]string{"en-US": "about-us", "ja": "about-ja"})
	rows, err := resolver.Alternatives([]string{"en-US", "zh-CN", "ja", "en-US"}, "/about")
	if err != nil {
		t.Fatalf("Alternatives 报错: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("应去重为 3 条，实际 %d", len(rows))
	}
	if rows[0].Lang != "zh-CN" || rows[0].Path != "/about" {
		t.Fatalf("默认语言应排首位: %+v", rows[0])
	}
	if rows[1].Path != "/en/about-us" || rows[2].Path == "" {
		t.Fatalf("其余语种按字典序: %+v", rows)
	}
}
