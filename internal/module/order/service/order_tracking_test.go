package orderservice

import (
	"strings"
	"testing"
)

func TestTrackingCSVIdentityAndValidation(t *testing.T) {
	const header = "order_no,tracking_no,status,occurred_at,location,detail\n"
	const row = "O1,00123,in_transit,2026-01-01T00:00:00Z,,\n"
	for _, bad := range []string{header, "bad\n" + row, header + strings.Repeat(row, 501), header + row + "\x00", strings.Repeat("x", trackingMaxBytes+1)} {
		if _, err := parseTrackingCSV(bad); err == nil {
			t.Fatalf("损坏或超限批次未拒绝 len=%d", len(bad))
		}
	}
	for _, tc := range []struct{ old, new, issue string }{{"00123", "1.23E+05", "identifier"}, {"in_transit", "finished", "status"}, {"00Z", "00", "time"}, {"00Z", "00.0000001Z", "time"}, {"O1,", "\"O1,", "columns"}} {
		out, err := parseTrackingCSV(header + strings.Replace(row, tc.old, tc.new, 1))
		if err != nil || len(out.Rows) != 1 || out.Rows[0].Issue != tc.issue || out.Rows[0].Line != 2 {
			t.Fatalf("校验 %+v：%+v %v", tc, out, err)
		}
	}
	key := trackingPair{"O1", "00123"}
	source := trackingSource{1, "package", "pkg1", "A"}
	other := trackingSource{1, "package", "pkg2", "A"}
	var original string
	for i, sources := range [][]trackingSource{{source}, {other}, {source, other}, nil} {
		out, err := parseTrackingCSV(header + row + strings.Replace(row, "2026-01-01T00:00:00Z", "2026-01-01T08:00:00+08:00", 1))
		if err != nil {
			t.Fatal(err)
		}
		events, err := matchTrackingRows(out, map[trackingPair][]trackingSource{key: sources}, nil, 1)
		if err != nil {
			t.Fatal(err)
		}
		if i >= 2 {
			if len(events) != 0 || out.Invalid != 2 || out.Revision != "" {
				t.Fatalf("归属缺失或多义 %+v", out)
			}
			continue
		}
		if len(events) != 1 || out.Existing != 1 || out.New != 1 || out.Revision == "" || out.Revision == original {
			t.Fatalf("不同来源需重新预览，重复时点只计一次 %+v", out)
		}
		original = out.Revision
	}
}
