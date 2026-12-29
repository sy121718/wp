// Command wp 是 go_wp 的统一框架入口。
//
// 用法：
//
//	go run ./cmd/wp <command> [args...]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// commandRunner 抽象子进程执行，测试注入假实现以避免真的编译。
type commandRunner interface {
	Run(ctx context.Context, dir, name string, args []string, stdout, stderr io.Writer) error
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, dir, name string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

// command 是命令表中的一项。
type command struct {
	name    string
	summary string
	usage   string
	tool    string   // 非空：委托 `go run <tool>`
	steps   []string // 组合命令：按顺序执行的 tool 列表
	local   func(d *dispatcher, ctx context.Context, args []string) int
}

const wireTool = "./cmd/module-wire"

var commands = []command{
	{name: "wire", summary: "生成模块依赖接线", usage: "wire [-check]", tool: wireTool},
	{name: "deps", summary: "查看模块依赖，使用 --used-by 查看哪些模块依赖它", usage: depsUsage, local: (*dispatcher).runDeps},
	{name: "check", summary: "只读校验模块接线、清单和路由门禁", usage: "check", local: (*dispatcher).runCheck},
	{name: "build", summary: "生成模块接线并编译服务", usage: "build [-o app]", local: (*dispatcher).runBuild},
	{name: "serve", summary: "生成模块接线并启动 HTTP 服务", usage: "serve [-config config.yaml] [-migrate-only] [-init-admin]", local: (*dispatcher).runServe},
	{name: "make:module", summary: "生成业务模块骨架", usage: "make:module [-display 显示名] <name>", tool: "./cmd/make-module"},
	{name: "make:component", summary: "生成可视化组件骨架", usage: "make:component [-display 显示名] [-interactive] [-ext] <name>", tool: "./cmd/make-component"},
	{name: "make:job", summary: "生成队列任务骨架（含 TaskType 与 handler）", usage: "make:job <module> <Job>", local: (*dispatcher).runMakeJob},
	{name: "make:event", summary: "生成事件监听骨架（pkg/event，应用未默认装配全局 Bus）", usage: "make:event <module> <Event>", local: (*dispatcher).runMakeEvent},
	{name: "build:assets", summary: "生成前端资产（go:embed 依赖）", usage: "build:assets", tool: "./cmd/assetbuild"},
	{name: "build:contracts", summary: "生成工作台契约后重建资产", usage: "build:contracts", steps: []string{"./cmd/workbench-contracts", "./cmd/assetbuild"}},
	{name: "module:info", summary: "查看模块清单与套件裁剪计划（计划态，非运行时开关）", usage: "module:info", tool: "./cmd/module-info"},
	{name: "check:module", summary: "检查单个模块的目录/manifest/双语词条/路由接线与 SQL 前缀", usage: "check:module <name>", local: (*dispatcher).runCheckModule},
	{name: "openapi", summary: "导出 OpenAPI 3.1 路径目录 JSON（非完整 DTO 契约）", usage: "openapi [-o path]", local: (*dispatcher).runOpenAPI},
	{name: "doctor", summary: "环境体检（运行时/配置/依赖/结构/可写性/端口）", usage: "doctor [-config config.yaml]", local: (*dispatcher).runDoctor},
}

type dispatcher struct {
	root   string
	stdout io.Writer
	stderr io.Writer
	runner commandRunner
	doctor doctorDeps
	gen    generatorDeps
}

func newDispatcher(root string, stdout, stderr io.Writer) (*dispatcher, error) {
	if root == "" {
		found, err := findRepoRoot()
		if err != nil {
			return nil, err
		}
		root = found
	}
	return &dispatcher{
		root:   root,
		stdout: stdout,
		stderr: stderr,
		runner: execRunner{},
		doctor: defaultDoctorDeps(),
		gen:    defaultGeneratorDeps(),
	}, nil
}

// findRepoRoot 从当前目录向上查找 go.mod。
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("取工作目录失败: %w", err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("从当前目录向上没有找到 go.mod，无法定位仓库根")
		}
		dir = parent
	}
}

// Execute 执行一次命令行调用并返回进程退出码。
func (d *dispatcher) Execute(ctx context.Context, args []string) int {
	if len(args) == 0 {
		d.printHelp()
		return 0
	}

	name := args[0]
	switch name {
	case "help", "-h", "--help", "-help":
		d.printHelp()
		return 0
	case "version", "--version":
		fmt.Fprintln(d.stdout, "wp (go_wp unified CLI)")
		return 0
	}

	cmd, ok := d.lookup(name)
	if !ok {
		fmt.Fprintf(d.stderr, "未知命令：%s\n\n", name)
		d.printHelpTo(d.stderr)
		return 2
	}
	if cmd.local != nil {
		return cmd.local(d, ctx, args[1:])
	}
	if cmd.tool != "" {
		return d.runTool(ctx, cmd.tool, args[1:])
	}
	for _, step := range cmd.steps {
		if code := d.runTool(ctx, step, args[1:]); code != 0 {
			return code
		}
	}
	return 0
}

func (d *dispatcher) lookup(name string) (command, bool) {
	for _, cmd := range commands {
		if cmd.name == name {
			return cmd, true
		}
	}
	return command{}, false
}

func (d *dispatcher) runTool(ctx context.Context, tool string, args []string) int {
	return d.runGo(ctx, append([]string{"run", tool}, args...)...)
}

func (d *dispatcher) runGo(ctx context.Context, full ...string) int {
	fmt.Fprintf(d.stdout, "→ go %s\n", strings.Join(full, " "))
	if err := d.runner.Run(ctx, d.root, "go", full, d.stdout, d.stderr); err != nil {
		fmt.Fprintf(d.stderr, "命令失败：go %s：%v\n", strings.Join(full, " "), err)
		return exitCodeOf(err)
	}
	return 0
}

func (d *dispatcher) runServe(ctx context.Context, args []string) int {
	if code := d.runTool(ctx, wireTool, nil); code != 0 {
		return code
	}
	return d.runTool(ctx, "./cmd", args)
}

func (d *dispatcher) runBuild(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	out := fs.String("o", "app", "服务可执行文件的输出路径")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(d.stderr, "用法：wp build [-o app]")
		return 2
	}
	if code := d.runTool(ctx, wireTool, nil); code != 0 {
		return code
	}
	return d.runGo(ctx, "build", "-o", *out, "./cmd")
}

// runCheck 先核对已提交的接线，保留过期文件供排查。门禁只检查声明，无需启动数据库。
func (d *dispatcher) runCheck(ctx context.Context, args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(d.stderr, "用法：wp check")
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			return 0
		}
		return 2
	}
	for _, tool := range []string{wireTool, "./cmd/module-info"} {
		if code := d.runTool(ctx, tool, []string{"-check"}); code != 0 {
			return code
		}
	}
	const checks = "^Test(ModuleManifestsAreConsistent|ModuleManifestsAreValid|ModuleUsesOwnConcreteService|ModuleEntryDirectoriesAreFlat|ModuleDepsContract|AllModuleBackgroundTasksAreWired|RouteRegistrationPlacementGate|RouterLayerDoesNotImportModelsOrDTOs)$"
	return d.runGo(ctx, "test", "-count=1", "-run", checks, "./internal/routers", "./public/test/architecture")
}

func exitCodeOf(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if code := exitErr.ExitCode(); code > 0 {
			return code
		}
	}
	return 1
}

func (d *dispatcher) printHelp() { d.printHelpTo(d.stdout) }

func (d *dispatcher) printHelpTo(w io.Writer) {
	fmt.Fprintln(w, "go_wp 统一框架入口")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "用法：go run ./cmd/wp <command> [args...]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "命令：")
	for _, cmd := range commands {
		fmt.Fprintf(w, "  %-16s %s\n", cmd.name, cmd.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "wp wire 更新接线，wp check 只读检查。wp serve 和 wp build 自动生成接线。")
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	d, err := newDispatcher("", os.Stdout, os.Stderr)
	if err != nil {
		// doctor 支持在脱离源码仓库的纯发行目录中运行（无 go.mod 时回落当前目录，校验内嵌摘要与目标配置）。
		if len(os.Args) > 1 && os.Args[1] == "doctor" {
			cwd, wdErr := os.Getwd()
			if wdErr == nil {
				d, err = newDispatcher(cwd, os.Stdout, os.Stderr)
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "wp:", err)
			os.Exit(1)
		}
	}
	os.Exit(d.Execute(ctx, os.Args[1:]))
}
