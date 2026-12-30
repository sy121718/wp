package table

import (
	"fmt"
	"go_wp/pkg/builder/core"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestColumnComparisonContract(t *testing.T) {
	p := &Props{CompareColumns: 2, Headers: []string{"指标", "A", "B", "C"}, Rows: [][]string{{"重量", "10g", "20g", "30g"}}}
	if err := validateExtra(p, "c"); err != nil {
		t.Fatal(err)
	}
	v := BuildView(p)
	if len(v.CompareSlots) != 2 || len(v.CompareOptions) != 3 || !v.HeaderLeft {
		t.Fatal(v)
	}
	html := renderWithEditable(t, p, false)
	for _, want := range []string{`data-table-compare`, `data-compare-controls hidden`, `data-compare-slot="1"`, `value="3"`, `<th scope="row">重量</th>`, `30g`} {
		if !strings.Contains(html, want) {
			t.Error(want)
		}
	}
	css := core.NewCSSBuckets()
	CompileCSS("cmp", p, css)
	if !strings.Contains(css.String(), "overflow-wrap: anywhere;") {
		t.Fatal("比较样式未生成", css.String())
	}
	for _, bad := range []*Props{{CompareColumns: 1}, {CompareColumns: 5}, {CompareColumns: 2, Headers: []string{"指标", "A", "B"}, HeaderPosition: "none"}, {CompareColumns: 4, Headers: []string{"指标", "A", "B"}}} {
		if validateExtra(bad, "c") == nil {
			t.Fatal("无效配置通过", bad)
		}
	}
}

func TestColumnComparisonBrowser(t *testing.T) {
	if os.Getenv("GOWP_JET_BROWSER") != "1" {
		t.Skip("设置 GOWP_JET_BROWSER=1 运行表格列比较浏览器验收")
	}
	var html strings.Builder
	for _, count := range []int{2, 4} {
		p := &Props{CompareColumns: count, Caption: fmt.Sprintf("参数比较%d", count), Headers: []string{"参数", "ATK A", "ATK B", "ATK C", "ATK D", "ATK E"}, Rows: [][]string{{"重量", "51g", "52g", "53g", "54g", "55g"}, {"传感器", strings.Repeat("Sensor", 15), "B", "C", "D", "E"}}}
		b := core.NewCSSBuckets()
		CompileCSS("t1", p, b)
		html.WriteString("<style>" + b.String() + "</style>" + renderWithEditable(t, p, false))
	}
	document := `<!doctype html><meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{margin:12px;font-family:system-ui}body>div{margin-bottom:24px}</style>` + html.String() + "<script>" + compareJS + ";initTableCompare();</script>"
	file := filepath.Join(t.TempDir(), "compare.html")
	if err := os.WriteFile(file, []byte(document), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "python3", "testdata/compare.py", file)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("列比较浏览器验收失败 %v\n%s", err, out)
	}
}
