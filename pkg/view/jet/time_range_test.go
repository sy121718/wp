package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view/ui"
)

func TestNativeTimeRange(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/time_range.html"}), false, []string{"", ".html"})
	tpl, err := set.Parse("range.html", `<span x-time-range :from=".StartsAt" :to=".EndsAt"></span>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ start, end, want string }{
		{"", "", "—"},
		{"2026-04-10T09:05", "", "2026-04-10 09:05 ~ …"},
		{"", "2026-04-10T09:05", "… ~ 2026-04-10 09:05"},
		{"2026-04-10T09:05", "2026-04-11T09:05:11+08:00", "2026-04-10 09:05 ~ 2026-04-11 09:05:11+08:00"},
		{"<script>", "A&B", "&lt;script&gt; ~ A&amp;B"},
	} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, struct{ StartsAt, EndsAt string }{tc.start, tc.end}); err != nil {
			t.Fatal(err)
		}
		want := `<span class="hint">` + tc.want + "</span>"
		if got := strings.TrimSpace(out.String()); got != want {
			t.Errorf("起止 %q、%q 得到 %q，需要 %q", tc.start, tc.end, got, want)
		}
	}
}
