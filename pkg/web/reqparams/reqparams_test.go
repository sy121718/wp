package reqparams

import (
	"net/url"
	"testing"
)

func TestFilterBaseURLValues(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		filters url.Values
		want    string
	}{
		{"空值", "/admin/masterdata/changes", url.Values{"entityType": {"", "  "}}, "/admin/masterdata/changes"},
		{"nil values", "/admin/masterdata/changes", nil, "/admin/masterdata/changes"},
		{"保留多值并跳过空白", "/admin/masterdata/changes", url.Values{"entityType": {"product", "", "order"}, "project": {"p1"}}, "/admin/masterdata/changes?entityType=product&entityType=order&project=p1"},
	}
	for _, tc := range cases {
		if got := FilterBaseURLValues(tc.path, tc.filters); got != tc.want {
			t.Errorf("%s：FilterBaseURLValues=%q，期望 %q", tc.name, got, tc.want)
		}
	}
}
