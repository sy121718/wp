package support

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDuplicateIndexAudit(t *testing.T) {
	if _, err := exec.LookPath("psql"); err != nil {
		if RequirePG() {
			t.Fatal(err)
		}
		t.Skip("未安装 psql")
	}
	db, err := NewPGTestDB(t)
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用: %v", err)
	}
	// 空库内分别覆盖排序、操作符类、排序规则、访问方法、附带列及约束。
	if err := db.Exec(`
CREATE TABLE index_audit (a int, b int, c text COLLATE "C", d text, e int, f int, g int);
CREATE INDEX sort_short ON index_audit(a DESC);
CREATE INDEX sort_long ON index_audit(a,b);
CREATE INDEX include_short ON index_audit(b);
CREATE INDEX include_long ON index_audit(b) INCLUDE (a);
CREATE INDEX class_short ON index_audit(c text_pattern_ops);
CREATE INDEX class_long ON index_audit(c,a);
CREATE INDEX collate_short ON index_audit(d COLLATE "C");
CREATE INDEX collate_long ON index_audit(d COLLATE "POSIX",b);
CREATE INDEX method_short ON index_audit USING hash(e);
CREATE INDEX method_long ON index_audit(e,b);
CREATE UNIQUE INDEX key_short ON index_audit(f);
CREATE INDEX key_long ON index_audit(f,b);
CREATE INDEX partial_short ON index_audit(g) WHERE g>0;
CREATE INDEX extra_short ON index_audit(g) INCLUDE (a);
CREATE UNIQUE INDEX probe_long ON index_audit(g,b,c);
`).Error; err != nil {
		t.Fatal(err)
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name == "" {
		t.Fatalf("无法确认测试库 %q: %v", name, err)
	}
	ep := localPGEndpoint()
	run := func(code int) string {
		t.Helper()
		cmd := exec.Command("bash", "../../../scripts/check-duplicate-indexes.sh", "--strict")
		cmd.Env = append(os.Environ(), "PGHOST="+ep.Host, "PGPORT="+ep.Port, "PGUSER="+ep.User, "PGPASSWORD="+ep.Password, "PGDATABASE="+name)
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
			t.Fatalf("巡检应返回 %d，实际 %v，输出 %s", code, err, out)
		}
		return string(out)
	}
	if got := run(0); !strings.Contains(got, "排序不同") || strings.Contains(got, "  前缀候选") {
		t.Fatalf("错误判定了非同序前缀: %s", got)
	}
	if err := db.Exec("CREATE INDEX probe_short ON index_audit(g,b)").Error; err != nil {
		t.Fatal(err)
	}
	got := run(1)
	if strings.Count(got, "  前缀候选") != 1 || !strings.Contains(got, "短索引 probe_short（扫描 0 次）") || !strings.Contains(got, "长索引 probe_long") {
		t.Fatalf("同序前缀或按索引统计的扫描次数错误: %s", got)
	}
}
