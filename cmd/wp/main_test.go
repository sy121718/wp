package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type runnerCall struct {
	dir  string
	name string
	args []string
}

type fakeRunner struct {
	calls []runnerCall
	err   error
}

func (f *fakeRunner) Run(_ context.Context, dir, name string, args []string, _, _ io.Writer) error {
	f.calls = append(f.calls, runnerCall{dir: dir, name: name, args: args})
	return f.err
}

func newTestDispatcher(t *testing.T, runner commandRunner) (*dispatcher, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	d, err := newDispatcher(t.TempDir(), stdout, stderr)
	if err != nil {
		t.Fatalf("构造 dispatcher 失败: %v", err)
	}
	if runner != nil {
		d.runner = runner
	}
	return d, stdout, stderr
}

func TestExecuteDispatchesToolCommand(t *testing.T) {
	runner := &fakeRunner{}
	d, _, _ := newTestDispatcher(t, runner)

	code := d.Execute(context.Background(), []string{"make:module", "demo", "-display", "演示"})
	if code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", code)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("应委托一次，实际 %d", len(runner.calls))
	}
	call := runner.calls[0]
	if call.name != "go" {
		t.Fatalf("应调用 go，实际 %q", call.name)
	}
	want := []string{"run", "./cmd/make-module", "demo", "-display", "演示"}
	if strings.Join(call.args, "|") != strings.Join(want, "|") {
		t.Fatalf("参数透传不符：%v", call.args)
	}
}

func TestExecuteServePassesFlags(t *testing.T) {
	runner := &fakeRunner{}
	d, stdout, _ := newTestDispatcher(t, runner)

	if code := d.Execute(context.Background(), []string{"serve", "-config", "config.yaml"}); code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", code)
	}
	want := []string{"run", "./cmd", "-config", "config.yaml"}
	if got := strings.Join(runner.calls[0].args, "|"); got != strings.Join(want, "|") {
		t.Fatalf("serve 参数透传不符：%v", runner.calls[0].args)
	}
	if !strings.Contains(stdout.String(), "go run ./cmd") {
		t.Fatalf("应打印委托命令，实际 %q", stdout.String())
	}
}

func TestExecuteCompositeBuildContracts(t *testing.T) {
	runner := &fakeRunner{}
	d, _, _ := newTestDispatcher(t, runner)

	if code := d.Execute(context.Background(), []string{"build:contracts"}); code != 0 {
		t.Fatalf("退出码应为 0，实际 %d", code)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("组合命令应执行两步，实际 %d", len(runner.calls))
	}
	if got := runner.calls[0].args[1]; got != "./cmd/workbench-contracts" {
		t.Fatalf("第一步应为 workbench-contracts，实际 %s", got)
	}
	if got := runner.calls[1].args[1]; got != "./cmd/assetbuild" {
		t.Fatalf("第二步应为 assetbuild，实际 %s", got)
	}
}

func TestExecuteStopsCompositeOnFailure(t *testing.T) {
	runner := &fakeRunner{err: errors.New("boom")}
	d, _, stderr := newTestDispatcher(t, runner)

	if code := d.Execute(context.Background(), []string{"build:contracts"}); code != 1 {
		t.Fatalf("失败应返回 1，实际 %d", code)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("第一步失败后不应继续，实际调用 %d 次", len(runner.calls))
	}
	if !strings.Contains(stderr.String(), "命令失败") {
		t.Fatalf("stderr 应提示失败，实际 %q", stderr.String())
	}
}

func TestExecuteUnknownCommand(t *testing.T) {
	runner := &fakeRunner{}
	d, _, stderr := newTestDispatcher(t, runner)

	if code := d.Execute(context.Background(), []string{"nope"}); code != 2 {
		t.Fatalf("未知命令应返回 2，实际 %d", code)
	}
	if len(runner.calls) != 0 {
		t.Fatal("未知命令不应执行任何子进程")
	}
	if !strings.Contains(stderr.String(), "未知命令") {
		t.Fatalf("stderr 应提示未知命令，实际 %q", stderr.String())
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	d, stdout, _ := newTestDispatcher(t, nil)

	if code := d.Execute(context.Background(), nil); code != 0 {
		t.Fatalf("无参数应返回 0，实际 %d", code)
	}
	out := stdout.String()
	for _, cmd := range commands {
		if !strings.Contains(out, cmd.name) {
			t.Fatalf("帮助缺少命令 %s：%s", cmd.name, out)
		}
	}
}

func TestMakeJobGeneratesSkeleton(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal/module/demo/service"), 0o755); err != nil {
		t.Fatal(err)
	}
	d, stdout, stderr := newTestDispatcher(t, nil)
	d.root = root

	if code := d.Execute(context.Background(), []string{"make:job", "demo", "SendMail"}); code != 0 {
		t.Fatalf("生成失败（code=%d）：%s", code, stderr.String())
	}

	target := filepath.Join(root, "internal/module/demo/service/send_mail_task.go")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("未生成文件: %v", err)
	}
	source := string(data)
	for _, want := range []string{
		`const TaskSendMail = "demo:send-mail"`,
		"type SendMailPayload struct",
		"func RegisterSendMailTaskHandler(db *gorm.DB)",
		"queue.Register(TaskSendMail, handleSendMail(db))",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("生成内容缺少 %q：\n%s", want, source)
		}
	}
	if !strings.Contains(stdout.String(), "RegisterTaskHandlers") {
		t.Fatalf("应打印接线提示，实际 %q", stdout.String())
	}

	// 再来一次必须拒绝覆盖。
	if code := d.Execute(context.Background(), []string{"make:job", "demo", "SendMail"}); code != 1 {
		t.Fatalf("重复生成应返回 1，实际 %d", code)
	}
	if !strings.Contains(stderr.String(), "拒绝覆盖") {
		t.Fatalf("stderr 应提示拒绝覆盖，实际 %q", stderr.String())
	}
}

func TestMakeEventGeneratesSkeleton(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal/module/shop/service"), 0o755); err != nil {
		t.Fatal(err)
	}
	d, _, stderr := newTestDispatcher(t, nil)
	d.root = root

	if code := d.Execute(context.Background(), []string{"make:event", "shop", "OrderPaid"}); code != 0 {
		t.Fatalf("生成失败（code=%d）：%s", code, stderr.String())
	}

	data, err := os.ReadFile(filepath.Join(root, "internal/module/shop/service/order_paid_event.go"))
	if err != nil {
		t.Fatalf("未生成文件: %v", err)
	}
	source := string(data)
	for _, want := range []string{
		"type OrderPaid struct",
		"func RegisterOrderPaidListeners(bus *event.Bus)",
		"bus.OnSync(handleOrderPaid)",
		`bus.OnDurable("event:shop:order-paid", handleOrderPaid)`,
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("生成内容缺少 %q：\n%s", want, source)
		}
	}
}

func TestMakeJobRejectsUnknownModule(t *testing.T) {
	d, _, stderr := newTestDispatcher(t, nil)

	if code := d.Execute(context.Background(), []string{"make:job", "ghost", "Do"}); code != 1 {
		t.Fatalf("未知模块应返回 1，实际 %d", code)
	}
	if !strings.Contains(stderr.String(), "不存在") {
		t.Fatalf("stderr 应提示模块不存在，实际 %q", stderr.String())
	}
}

func TestGenerateNameValidation(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "internal/module/demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	d, _, _ := newTestDispatcher(t, nil)
	d.root = root

	for _, args := range [][]string{
		{"make:job", "demo"},
		{"make:job", "Bad_Module", "Do"},
		{"make:job", "demo", "lowercase"},
	} {
		if code := d.Execute(context.Background(), args); code != 2 {
			t.Fatalf("%v 应返回 2，实际 %d", args, code)
		}
	}
}

func TestSnakeAndKebabCase(t *testing.T) {
	cases := map[string]string{
		"SendMail":  "send_mail",
		"OrderPaid": "order_paid",
		"Job":       "job",
	}
	for input, want := range cases {
		if got := snakeCase(input); got != want {
			t.Fatalf("snakeCase(%q)=%q，期望 %q", input, got, want)
		}
		if got := kebabCase(input); got != strings.ReplaceAll(want, "_", "-") {
			t.Fatalf("kebabCase(%q)=%q", input, got)
		}
	}
}

func fakeDoctorDeps(dialErr error, dialOK bool) doctorDeps {
	return doctorDeps{
		dial: func(_, _ string, _ time.Duration) (net.Conn, error) {
			if dialErr != nil {
				return nil, dialErr
			}
			client, server := net.Pipe()
			_ = server.Close()
			return client, nil
		},
		readFile: func(string) ([]byte, error) { return []byte("module go_wp\n\ngo 1.24.0\n"), nil },
		writeProbe: func(dir string) error {
			if dialOK {
				return nil
			}
			return errors.New("read-only")
		},
		glob: func(pattern string) ([]string, error) {
			if strings.Contains(pattern, "schema") {
				return []string{"a.sql", "b.sql"}, nil
			}
			return []string{"admin.json"}, nil
		},
		schemaHash: func() string { return "0123456789abcdef" },
		langHash:   func() string { return "fedcba9876543210" },
		goVersion:  func() string { return "go1.27.4" },
		getenv:     func(string) string { return "" },
	}
}

func writeDoctorConfig(t *testing.T, body string) (string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, path
}

func TestDoctorReportAllGood(t *testing.T) {
	root, path := writeDoctorConfig(t, `
server:
  port: 8080
database:
  host: 127.0.0.1
  port: 5432
  dbname: wp
  user: sky
redis:
  enabled: false
`)
	deps := fakeDoctorDeps(errors.New("dial failed"), true)
	// 端口探测：postgres 必失败、redis 关闭、HTTP 端口应判空闲（dial 失败）。
	report := deps.run(root, path)

	if code := report.exitCode(); code != 1 {
		t.Fatalf("postgres 不可达应返回 1，实际 %d（%+v）", code, report.results)
	}
	var redis, port checkResult
	for _, item := range report.results {
		switch item.Name {
		case "redis":
			redis = item
		case "port":
			port = item
		}
	}
	if redis.Status != statusWarn || !strings.Contains(redis.Detail, "not_enabled") {
		t.Fatalf("redis 关闭应优雅降级为 not_enabled：%+v", redis)
	}
	if port.Status != statusOK {
		t.Fatalf("端口空闲应判 ok：%+v", port)
	}
}

func TestDoctorReportsOccupiedPort(t *testing.T) {
	root, path := writeDoctorConfig(t, "server:\n  port: 8080\n")
	// 全部可达：postgres 与 HTTP 端口都判为「可达/占用」。
	deps := fakeDoctorDeps(nil, true)
	report := deps.run(root, path)

	var port checkResult
	for _, item := range report.results {
		if item.Name == "port" {
			port = item
		}
	}
	if port.Status != statusWarn || !strings.Contains(port.Detail, "已被占用") {
		t.Fatalf("端口占用应提示 warn：%+v", port)
	}
}

func TestDoctorConfigMissingFallsBackToDefaults(t *testing.T) {
	root := t.TempDir()
	deps := fakeDoctorDeps(errors.New("dial failed"), true)
	report := deps.run(root, "config.yaml")

	var cfg checkResult
	for _, item := range report.results {
		if item.Name == "config" {
			cfg = item
		}
	}
	if cfg.Status != statusWarn || !strings.Contains(cfg.Detail, "默认地址") {
		t.Fatalf("缺配置应提示默认探测：%+v", cfg)
	}
}

func TestDeclaredGoVersion(t *testing.T) {
	if got := declaredGoVersion("module x\n\ngo 1.24.0\n"); got != "1.24.0" {
		t.Fatalf("解析 go 指令失败：%q", got)
	}
	if got := declaredGoVersion("module x\n"); got != "" {
		t.Fatalf("无 go 指令应返回空：%q", got)
	}
}

func TestDoctorMemoryAndDBPoolChecks(t *testing.T) {
	t.Run("缺配 GOMEMLIMIT 与生命周期时告警不失败", func(t *testing.T) {
		root, path := writeDoctorConfig(t, "server:\n  port: 8080\n")
		deps := fakeDoctorDeps(errors.New("dial failed"), true)
		deps.dial = func(_, addr string, _ time.Duration) (net.Conn, error) {
			if strings.HasSuffix(addr, ":5432") {
				c, s := net.Pipe()
				_ = s.Close()
				return c, nil
			}
			return nil, errors.New("free port")
		}
		report := deps.run(root, path)
		if report.exitCode() != 0 {
			t.Fatalf("缺配 GOMEMLIMIT/dbpool 仅应 warn 不应失败：%d (%+v)", report.exitCode(), report.results)
		}
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		if byName["memory"].Status != statusWarn || !strings.Contains(byName["memory"].Detail, "GOMEMLIMIT") {
			t.Fatalf("期望 memory 给出 warn 建议：%+v", byName["memory"])
		}
		if byName["dbpool"].Status != statusWarn || !strings.Contains(byName["dbpool"].Detail, "ConnMaxLifetime") {
			t.Fatalf("期望 dbpool 给出 warn 建议：%+v", byName["dbpool"])
		}
	})

	t.Run("配齐 GOMEMLIMIT 与连接池生命周期时通过", func(t *testing.T) {
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
database:
  host: 127.0.0.1
  port: 5432
  max_open_conns: 60
  max_idle_conns: 12
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
`)
		deps := fakeDoctorDeps(nil, true)
		deps.getenv = func(k string) string {
			if k == "GOMEMLIMIT" {
				return "512MiB"
			}
			if k == "GOGC" {
				return "100"
			}
			return ""
		}
		report := deps.run(root, path)
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		if byName["memory"].Status != statusOK {
			t.Fatalf("已配置 GOMEMLIMIT 应为 ok：%+v", byName["memory"])
		}
		if byName["dbpool"].Status != statusOK || !strings.Contains(byName["dbpool"].Detail, "MaxOpenConns=60") {
			t.Fatalf("已配齐 dbpool 应为 ok：%+v", byName["dbpool"])
		}
	})
}
