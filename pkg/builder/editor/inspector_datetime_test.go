package editor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/evanw/esbuild/pkg/api"
)

func TestDateTimeControlConversions(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node 未安装")
	}
	result := api.Build(api.BuildOptions{EntryPoints: []string{"src/js/editor/methods/controls/datetime.ts"}, Bundle: true, Write: false, Platform: api.PlatformNode, Format: api.FormatCommonJS})
	if len(result.Errors) > 0 {
		t.Fatal(result.Errors)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "datetime.cjs")
	if err = os.WriteFile(file, result.OutputFiles[0].Contents, 0600); err != nil {
		t.Fatal(err)
	}
	script := `const assert=require('node:assert/strict');const {storeToInput,inputToStore}=require(process.argv[1]);
 for(const [raw,want] of [['2030-01-03 03:04:05 ','2030-01-03T03:04:05'],['2030-01-03T11:04:05+08:00','2030-01-03T03:04:05'],['2030-01-03T03:04:05.123Z','2030-01-03T03:04:05.123'],['2030-01-03','2030-01-03T00:00:00'],['','']])assert.equal(storeToInput(raw),want);
 assert.equal(inputToStore('2030-01-03T03:04:05.123'),'2030-01-03 03:04:05.123');assert.equal(inputToStore('2030-01-03T03:04'),'2030-01-03 03:04:00');assert.equal(inputToStore(''),'');
 `
	out, err := exec.Command(node, "-e", script, file).CombinedOutput()
	if err != nil {
		t.Fatalf("日期转换失败: %v\n%s", err, out)
	}
}

func TestInspectorDateTimePreservesUTCAndSeconds(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"2030-01-03 03:04:05 ", "2030-01-03T03:04:05"},
		{"2030-01-03T11:04:05+08:00", "2030-01-03T03:04:05"},
		{"2030-01-03", "2030-01-03T00:00:00"},
		{"2030-01-03T03:04:05.123Z", "2030-01-03T03:04:05.123"},
		{"", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			f := inspectorFieldOf(context.Background(), InspectorSchemaItem{Key: "targetDate", Kind: "datetime", Label: "目标时间"}, map[string]any{"targetDate": tc.input}, InspectorInput{})
			if f.UI != "datetime" || f.Value != tc.want {
				t.Fatalf("datetime field = %+v, want UI=datetime Value=%q", f, tc.want)
			}
		})
	}
}
