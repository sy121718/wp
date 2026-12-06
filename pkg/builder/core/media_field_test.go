package core

import "testing"

func TestParseMediaURLs(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []MediaURL
	}{
		{"字符串数组", `["a.jpg","b.jpg"]`, []MediaURL{{URL: "a.jpg"}, {URL: "b.jpg"}}},
		{"对象数组", `[{"url":"a.jpg","alt":"甲","caption":"图一"}]`, []MediaURL{{URL: "a.jpg", Alt: "甲", Caption: "图一"}}},
		{"src 键", `[{"src":"s.jpg"}]`, []MediaURL{{URL: "s.jpg"}}},
		{"逗号分隔", `a.jpg, b.jpg`, []MediaURL{{URL: "a.jpg"}, {URL: "b.jpg"}}},
		{"空值", `  `, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseMediaURLs(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseMediaURLs(%q) = %+v，期望 %+v", tc.raw, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("第 %d 项 = %+v，期望 %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
