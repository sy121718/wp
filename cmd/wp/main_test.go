package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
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

	code := d.Execute(context.Background(), []string{"make:module", "-display", "演示", "demo"})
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
	want := []string{"run", "./cmd/make-module", "-display", "演示", "demo"}
	if strings.Join(call.args, "|") != strings.Join(want, "|") {
		t.Fatalf("参数透传不符：%v", call.args)
	}
}

func TestModuleCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want [][]string
	}{
		{[]string{"wire"}, [][]string{{"run", "./cmd/module-wire"}}},
		{[]string{"serve", "-config", "dev config.yaml", "-migrate-only"}, [][]string{{"run", "./cmd/module-wire"}, {"run", "./cmd", "-config", "dev config.yaml", "-migrate-only"}}},
		{[]string{"build"}, [][]string{{"run", "./cmd/module-wire"}, {"build", "-o", "app", "./cmd"}}},
		{[]string{"build", "-o", "out/wp server"}, [][]string{{"run", "./cmd/module-wire"}, {"build", "-o", "out/wp server", "./cmd"}}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			runner := &fakeRunner{}
			d, stdout, stderr := newTestDispatcher(t, runner)
			if code := d.Execute(t.Context(), tc.args); code != 0 || len(runner.calls) != len(tc.want) {
				t.Fatalf("退出码 %d，调用 %v，错误 %s", code, runner.calls, stderr)
			}
			for i, call := range runner.calls {
				if call.dir != d.root || call.name != "go" || !slices.Equal(call.args, tc.want[i]) || !strings.Contains(stdout.String(), "go "+strings.Join(tc.want[i], " ")) {
					t.Fatalf("调用 %d 不符 %+v，日志 %s", i, call, stdout)
				}
			}
		})
	}
}

func TestModuleCheckIsReadOnly(t *testing.T) {
	runner := &fakeRunner{}
	d, _, stderr := newTestDispatcher(t, runner)
	if code := d.Execute(t.Context(), []string{"check"}); code != 0 || len(runner.calls) != 3 {
		t.Fatalf("退出码 %d，调用 %v，错误 %s", code, runner.calls, stderr)
	}
	if !slices.Equal(runner.calls[0].args, []string{"run", "./cmd/module-wire", "-check"}) || !slices.Equal(runner.calls[1].args, []string{"run", "./cmd/module-info", "-check"}) {
		t.Fatalf("check 应只读校验生成文件与清单，调用 %v", runner.calls)
	}
	gates := runner.calls[2].args
	if gates[0] != "test" || !slices.Contains(gates, "-run") || !strings.Contains(strings.Join(gates, " "), "RouteRegistrationPlacementGate") {
		t.Fatalf("缺少定向路由门禁 %v", gates)
	}
}

func TestModuleCommandsStopOnWireFailure(t *testing.T) {
	for _, cmd := range []string{"check", "serve", "build"} {
		runner := &fakeRunner{err: errors.New("loyalty.Orders missing")}
		d, _, stderr := newTestDispatcher(t, runner)
		if code := d.Execute(t.Context(), []string{cmd}); code != 1 || len(runner.calls) != 1 || !slices.Contains(runner.calls[0].args, "./cmd/module-wire") || !strings.Contains(stderr.String(), "loyalty.Orders missing") {
			t.Errorf("%s 未停止或丢失主错误，退出码 %d，调用 %v，错误 %s", cmd, code, runner.calls, stderr)
		}
	}
}

func TestModuleCommandsRejectInvalidFlagsBeforeWriting(t *testing.T) {
	for _, args := range [][]string{{"build", "-o", ""}, {"build", "./cmd"}, {"check", "--write"}, {"build", "--unknown"}} {
		runner := &fakeRunner{}
		d, _, stderr := newTestDispatcher(t, runner)
		if code := d.Execute(t.Context(), args); code != 2 || len(runner.calls) != 0 || stderr.Len() == 0 {
			t.Errorf("参数 %v，退出码 %d，调用 %v，错误 %s", args, code, runner.calls, stderr)
		}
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
	if cfg.Status != statusFail || !strings.Contains(cfg.Detail, "配置加载/校验失败") {
		t.Fatalf("缺配置应判 fail 而非默认绿灯：%+v", cfg)
	}
	if report.exitCode() != 1 {
		t.Fatalf("缺配置应返回退出码 1，实际 %d", report.exitCode())
	}
}

func TestDoctorStrictConfigAndRequiredRedis(t *testing.T) {
	t.Run("多文档 YAML 应判 config 失败", func(t *testing.T) {
		root, path := writeDoctorConfig(t, "server:\n  port: 8080\n---\nredis:\n  enabled: true\n")
		deps := fakeDoctorDeps(nil, true)
		report := deps.run(root, path)
		if report.exitCode() != 1 {
			t.Fatalf("多文档 YAML 应导致 doctor 失败：%+v", report.results)
		}
	})

	t.Run("release 或 redis 队列下 Redis 不可达应判失败", func(t *testing.T) {
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
  mode: release
database:
  host: 127.0.0.1
  port: 5432
  require_rls_role: true
redis:
  enabled: true
  host: 127.0.0.1
  port: 6379
queue:
  enabled: true
  provider: redis
`)
		deps := fakeDoctorDeps(errors.New("dial failed"), true)
		deps.dial = func(_, addr string, _ time.Duration) (net.Conn, error) {
			if strings.HasSuffix(addr, ":5432") {
				c, s := net.Pipe()
				_ = s.Close()
				return c, nil
			}
			return nil, errors.New("redis down")
		}
		report := deps.run(root, path)
		var redisRes checkResult
		for _, r := range report.results {
			if r.Name == "redis" {
				redisRes = r
			}
		}
		if redisRes.Status != statusFail || report.exitCode() != 1 {
			t.Fatalf("release+redis 队列下 Redis 不可达应 fail：%+v", redisRes)
		}
	})
}

func TestDoctorReleaseModeRequiresRedisSessionStorage(t *testing.T) {
	baseEnv := func(k string) string {
		if k == "GOMEMLIMIT" {
			return "512MiB"
		}
		if k == "GOGC" {
			return "100"
		}
		return ""
	}
	pgOnlyDial := func(_, addr string, _ time.Duration) (net.Conn, error) {
		if strings.HasSuffix(addr, ":5432") {
			c, s := net.Pipe()
			_ = s.Close()
			return c, nil
		}
		return nil, errors.New("unreachable")
	}

	t.Run("release 且队列关闭且 redis.enabled=false 必须判 fail", func(t *testing.T) {
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
  mode: release
database:
  host: 127.0.0.1
  port: 5432
  dbname: wp
  user: sky
  require_rls_role: true
  max_open_conns: 60
  max_idle_conns: 12
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
redis:
  enabled: false
queue:
  enabled: false
`)
		deps := fakeDoctorDeps(errors.New("unreachable"), true)
		deps.dial = pgOnlyDial
		deps.getenv = baseEnv
		report := deps.run(root, path)
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		for name, r := range byName {
			if name != "redis" && r.Status == statusFail {
				t.Fatalf("除 redis 外不应有失败项（避免假绿）：%s=%+v", name, r)
			}
		}
		if byName["redis"].Status != statusFail || report.exitCode() != 1 {
			t.Fatalf("release 模式禁用 Redis 必须 fail 且退出码 1：redis=%+v exit=%d", byName["redis"], report.exitCode())
		}
	})

	t.Run("启用但不可达必须判 fail", func(t *testing.T) {
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
  mode: release
database:
  host: 127.0.0.1
  port: 5432
  require_rls_role: true
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
redis:
  enabled: true
  host: 127.0.0.1
  port: 6379
queue:
  enabled: false
`)
		deps := fakeDoctorDeps(errors.New("unreachable"), true)
		deps.dial = pgOnlyDial
		deps.getenv = baseEnv
		report := deps.run(root, path)
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		if byName["redis"].Status != statusFail || report.exitCode() != 1 {
			t.Fatalf("Redis 启用但不可达必须 fail 且退出码 1：redis=%+v exit=%d", byName["redis"], report.exitCode())
		}
	})

	t.Run("仅 TCP 可达但不是真实 Redis PING 响应必须判 fail", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		go func() {
			for {
				conn, aerr := ln.Accept()
				if aerr != nil {
					return
				}
				_, _ = conn.Write([]byte("NOT_REDIS\r\n"))
				_ = conn.Close()
			}
		}()
		_, portStr, _ := net.SplitHostPort(ln.Addr().String())
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
  mode: release
database:
  host: 127.0.0.1
  port: 5432
  require_rls_role: true
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
redis:
  enabled: true
  host: 127.0.0.1
  port: `+portStr+`
queue:
  enabled: false
`)
		deps := defaultDoctorDeps()
		redisAddr := ln.Addr().String()
		deps.dial = func(network, addr string, timeout time.Duration) (net.Conn, error) {
			if addr == redisAddr {
				return net.DialTimeout(network, addr, timeout)
			}
			return pgOnlyDial(network, addr, timeout)
		}
		deps.readFile = func(string) ([]byte, error) { return []byte("module go_wp\n\ngo 1.24.0\n"), nil }
		deps.writeProbe = func(string) error { return nil }
		deps.glob = func(p string) ([]string, error) {
			if strings.Contains(p, "schema") {
				return []string{"a.sql"}, nil
			}
			return []string{"admin.json"}, nil
		}
		deps.schemaHash = func() string { return "0123456789abcdef" }
		deps.langHash = func() string { return "fedcba9876543210" }
		deps.getenv = baseEnv
		report := deps.run(root, path)
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		if byName["redis"].Status != statusFail || report.exitCode() != 1 || !strings.Contains(byName["redis"].Detail, "非预期 PING 响应") {
			t.Fatalf("非 Redis TCP 监听不得判为可用：redis=%+v exit=%d", byName["redis"], report.exitCode())
		}
	})

	t.Run("真实 RESP PING 返回 PONG 时判 ok 且退出码 0", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		go func() {
			for {
				conn, aerr := ln.Accept()
				if aerr != nil {
					return
				}
				buf := make([]byte, 256)
				for {
					n, rerr := conn.Read(buf)
					if rerr != nil || n == 0 {
						break
					}
					req := string(buf[:n])
					if strings.Contains(strings.ToUpper(req), "PING") {
						_, _ = conn.Write([]byte("+PONG\r\n"))
					} else {
						_, _ = conn.Write([]byte("+OK\r\n"))
					}
				}
				_ = conn.Close()
			}
		}()
		_, portStr, _ := net.SplitHostPort(ln.Addr().String())
		root, path := writeDoctorConfig(t, `
server:
  port: 8080
  mode: release
database:
  host: 127.0.0.1
  port: 5432
  require_rls_role: true
  conn_max_lifetime: 30m
  conn_max_idle_time: 5m
redis:
  enabled: true
  host: 127.0.0.1
  port: `+portStr+`
queue:
  enabled: false
`)
		deps := defaultDoctorDeps()
		redisAddr := ln.Addr().String()
		deps.dial = func(network, addr string, timeout time.Duration) (net.Conn, error) {
			if addr == redisAddr {
				return net.DialTimeout(network, addr, timeout)
			}
			return pgOnlyDial(network, addr, timeout)
		}
		deps.readFile = func(string) ([]byte, error) { return []byte("module go_wp\n\ngo 1.24.0\n"), nil }
		deps.writeProbe = func(string) error { return nil }
		deps.glob = func(p string) ([]string, error) {
			if strings.Contains(p, "schema") {
				return []string{"a.sql"}, nil
			}
			return []string{"admin.json"}, nil
		}
		deps.schemaHash = func() string { return "0123456789abcdef" }
		deps.langHash = func() string { return "fedcba9876543210" }
		deps.getenv = baseEnv
		report := deps.run(root, path)
		byName := map[string]checkResult{}
		for _, r := range report.results {
			byName[r.Name] = r
		}
		if byName["redis"].Status != statusOK || report.exitCode() != 0 {
			t.Fatalf("RESP PONG 应判 ok 且退出码 0：redis=%+v exit=%d all=%+v", byName["redis"], report.exitCode(), report.results)
		}
	})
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

func TestMakeJobAndEventDetectExistingPackageAndLongName(t *testing.T) {
	root := t.TempDir()
	modName := "contenttemplate"
	svcDir := filepath.Join(root, "internal/module", modName, "service")
	if err := os.MkdirAll(svcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svcDir, "existing.go"), []byte("package customsvc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, _, stderr := newTestDispatcher(t, nil)
	d.root = root

	if code := d.Execute(context.Background(), []string{"make:job", modName, "RebuildIndex"}); code != 0 {
		t.Fatalf("make:job 失败（code=%d）：%s", code, stderr.String())
	}
	jobData, err := os.ReadFile(filepath.Join(svcDir, "rebuild_index_task.go"))
	if err != nil {
		t.Fatalf("读取生成 job 失败：%v", err)
	}
	if !strings.Contains(string(jobData), "package customsvc") {
		t.Fatalf("应沿用现有包名 customsvc，实际：\n%s", jobData)
	}

	if code := d.Execute(context.Background(), []string{"make:event", modName, "TemplatePublished"}); code != 0 {
		t.Fatalf("make:event 失败（code=%d）：%s", code, stderr.String())
	}
	evtData, err := os.ReadFile(filepath.Join(svcDir, "template_published_event.go"))
	if err != nil {
		t.Fatalf("读取生成 event 失败：%v", err)
	}
	if !strings.Contains(string(evtData), "package customsvc") {
		t.Fatalf("event 应沿用现有包名 customsvc，实际：\n%s", evtData)
	}

	// 重复生成应拒绝覆盖（返回非 0）
	if code := d.Execute(context.Background(), []string{"make:job", modName, "RebuildIndex"}); code == 0 {
		t.Fatal("重复 make:job 应返回非 0")
	}
}
