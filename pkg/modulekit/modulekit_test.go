package modulekit

import (
	"strings"
	"testing"
)

func TestValidateAcceptsDistinctManifests(t *testing.T) {
	err := Validate([]Manifest{
		{Name: "masterdata", Tables: []string{"master_data_changes"}, I18nShards: []string{"masterdata"}},
		{Name: "fx", Tables: []string{"currency_rates", "fx_settings"}, I18nShards: []string{"fx"}},
	})
	if err != nil {
		t.Fatalf("互不重叠的声明应通过：%v", err)
	}
}

func TestValidateRejectsDuplicatesAndBadKeys(t *testing.T) {
	cases := []struct {
		name      string
		manifests []Manifest
		want      string
	}{
		{
			name:      "缺名字",
			manifests: []Manifest{{Tables: []string{"a"}}},
			want:      "缺少 Name",
		},
		{
			name:      "模块名重复",
			manifests: []Manifest{{Name: "a"}, {Name: "a"}},
			want:      "模块名 \"a\" 重复",
		},
		{
			name:      "表重复归属",
			manifests: []Manifest{{Name: "a", Tables: []string{"t"}}, {Name: "b", Tables: []string{"t"}}},
			want:      "同时归属",
		},
		{
			name:      "词条分片重复",
			manifests: []Manifest{{Name: "a", I18nShards: []string{"s"}}, {Name: "b", I18nShards: []string{"s"}}},
			want:      "同时归属",
		},
		{
			name:      "带路径",
			manifests: []Manifest{{Name: "a", Tables: []string{"tables/x"}}},
			want:      "必须是文件名",
		},
		{
			name:      "带后缀",
			manifests: []Manifest{{Name: "a", Tables: []string{"x.sql"}}},
			want:      "必须是文件名",
		},
		{
			name:      "空条目",
			manifests: []Manifest{{Name: "a", EntityTypes: []string{" "}}},
			want:      "含空条目",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.manifests)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望错误包含 %q，实际 %v", tc.want, err)
			}
		})
	}
}
