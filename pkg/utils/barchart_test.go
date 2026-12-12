package utils

import (
	"math"
	"testing"
)

func TestLayoutBarChartSingleAndDualSeries(t *testing.T) {
	single := LayoutBarChart([]BarChartPoint{
		{Label: "2026-12-01", Value: 0, ValueText: "0"},
		{Label: "2026-12-02", Value: 100, ValueText: "100"},
	})
	if len(single) != 2 {
		t.Fatalf("expected 2 points, got %d", len(single))
	}
	if single[0].BarHeight != 0 || single[1].BarHeight != 135 || single[1].BarY != 0 {
		t.Fatalf("unexpected bar geometry: %+v", single)
	}
	if single[0].LabelAxis() != "" && single[0].AxisLabel != "12-01" {
		t.Fatalf("unexpected axis label")
	}
	if single[0].LabelAnchor != "start" || single[1].LabelAnchor != "end" {
		t.Fatalf("expected start/end anchors, got %q / %q", single[0].LabelAnchor, single[1].LabelAnchor)
	}

	dual := LayoutBarChart([]BarChartPoint{
		{Label: "2026-12-01", Value: 200, Secondary: 50, SecondaryText: "50"},
	})
	if dual[0].BarWidth <= 0 || dual[0].SecWidth <= 0 || dual[0].SecX <= dual[0].X {
		t.Fatalf("expected dual series side-by-side layout, got %+v", dual[0])
	}
}

func (p BarChartPoint) LabelAxis() string { return p.AxisLabel }

func TestStackedSegmentLayoutAndShareBar(t *testing.T) {
	widths, offsets := StackedSegmentLayout([]float64{25, 25, 50})
	if math.Abs(widths[0]-25) > 0.1 || math.Abs(offsets[2]-50) > 0.1 {
		t.Fatalf("unexpected segments: w=%v o=%v", widths, offsets)
	}
	if w := ShareBarWidth(1, 1000); w != 4 {
		t.Fatalf("expected min visible width 4, got %v", w)
	}
	if pct := ClampPct(30, 60); pct != 50 {
		t.Fatalf("expected 50, got %v", pct)
	}
}
