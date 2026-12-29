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

func TestIndexUsageDiffRequiresComparableSamples(t *testing.T) {
	if _, err := exec.LookPath("psql"); err != nil {
		if RequirePG() {
			t.Fatal(err)
		}
		t.Skip("未安装 psql")
	}
	db := NewMigratedPGTestDB(t)
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name == "" {
		t.Fatalf("无法确认测试库 %q: %v", name, err)
	}
	ep := localPGEndpoint()
	dir := t.TempDir()
	run := func(ok bool, mode, key string) string {
		t.Helper()
		cmd := exec.Command("bash", "../../../scripts/index-usage-report.sh", mode, key)
		cmd.Env = append(os.Environ(), "PGHOST="+ep.Host, "PGPORT="+ep.Port, "PGUSER="+ep.User, "PGPASSWORD="+ep.Password, "PGDATABASE="+name,
			"DB_NAME=", "DB_USER=", "DB_PASSWORD=", "DB_HOST=", "DB_PORT=", "INDEX_SNAPSHOT_DIR="+dir)
		out, err := cmd.CombinedOutput()
		if ok != (err == nil) {
			t.Fatalf("巡检 %s %s 意外结果 %v: %.300s", mode, key, err, out)
		}
		return string(out)
	}
	if err := db.Exec("CREATE INDEX usage_stable ON loyalty_lots(granted); CREATE INDEX usage_rebuilt ON loyalty_lots(spent)").Error; err != nil {
		t.Fatal(err)
	}
	run(true, "--save", "index_test")
	if err := db.Exec("DROP INDEX usage_rebuilt; CREATE INDEX usage_rebuilt ON loyalty_lots(spent); CREATE INDEX usage_new ON loyalty_lots(expired)").Error; err != nil {
		t.Fatal(err)
	}
	out := run(true, "--diff", "index_test")
	if !strings.Contains(out, "usage_stable") || strings.Contains(out, "usage_rebuilt") || strings.Contains(out, "usage_new") {
		t.Fatal("零增量只适用于两次采样均存在的同一索引")
	}
	if err := os.WriteFile(dir+"/old.tsv", []byte("table\tidx\t0\t0\t0\t8192\tplain\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run(false, "--diff", "old")
	// 使用不同采样标识模拟统计重置，不要求测试角色具备重置实例计数的权限。
	baseline, err := os.ReadFile(dir + "/index_test.tsv")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(baseline)), "\n")
	for i, row := range rows {
		fields := strings.Split(row, "\t")
		if len(fields) != 10 {
			t.Fatalf("采样字段错误 %q", row)
		}
		fields[7] = "old-period"
		rows[i] = strings.Join(fields, "\t")
	}
	if err = os.WriteFile(dir+"/reset.tsv", []byte(strings.Join(rows, "\n")), 0600); err != nil {
		t.Fatal(err)
	}
	run(false, "--diff", "reset")
	run(false, "--save", "../outside")
}
