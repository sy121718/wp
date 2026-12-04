package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	moduleNameRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,7}$`)
	exportNameRe = regexp.MustCompile(`^[A-Z][A-Za-z0-9]{1,40}$`)
)

// generatorDeps 抽象文件与格式化操作，测试注入临时目录。
type generatorDeps struct {
	stat      func(path string) (fs.FileInfo, error)
	writeFile func(path string, data []byte, perm fs.FileMode) error
	format    func(src []byte) ([]byte, error)
}

func defaultGeneratorDeps() generatorDeps {
	return generatorDeps{
		stat:      os.Stat,
		writeFile: os.WriteFile,
		format:    format.Source,
	}
}

func (d *dispatcher) runMakeJob(_ context.Context, args []string) int {
	return d.runGenerator("make:job", "make:job <module> <Job>", args, d.gen.jobSource)
}

func (d *dispatcher) runMakeEvent(_ context.Context, args []string) int {
	return d.runGenerator("make:event", "make:event <module> <Event>", args, d.gen.eventSource)
}

type sourceBuilder func(module, name string) (fileSuffix string, source []byte, err error)

func (d *dispatcher) runGenerator(label, usage string, args []string, build sourceBuilder) int {
	fs := flag.NewFlagSet(label, flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintf(d.stderr, "用法：go run ./cmd/wp %s\n", usage)
		return 2
	}

	module := strings.TrimSpace(fs.Arg(0))
	name := strings.TrimSpace(fs.Arg(1))
	if !moduleNameRe.MatchString(module) {
		fmt.Fprintf(d.stderr, "模块名 %q 非法：小写字母开头，长度 2~8\n", module)
		return 2
	}
	if !exportNameRe.MatchString(name) {
		fmt.Fprintf(d.stderr, "名称 %q 非法：大写字母开头的导出标识符，长度 2~41\n", name)
		return 2
	}

	moduleDir := filepath.Join(d.root, "internal/module", module)
	if _, err := d.gen.stat(moduleDir); err != nil {
		fmt.Fprintf(d.stderr, "模块 %s 不存在：%v\n先跑 make:module %s 创建模块\n", module, err, module)
		return 1
	}

	suffix, source, err := build(module, name)
	if err != nil {
		fmt.Fprintf(d.stderr, "生成模板失败：%v\n", err)
		return 1
	}
	formatted, err := d.gen.format(source)
	if err != nil {
		fmt.Fprintf(d.stderr, "生成代码格式非法（生成器模板有误）：%v\n", err)
		return 1
	}

	target := filepath.Join(moduleDir, "service", snakeCase(name)+suffix)
	if _, err := d.gen.stat(target); err == nil {
		fmt.Fprintf(d.stderr, "目标文件已存在，拒绝覆盖：%s\n", target)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fmt.Fprintf(d.stderr, "创建目录失败：%v\n", err)
		return 1
	}
	if err := d.gen.writeFile(target, formatted, 0o644); err != nil {
		fmt.Fprintf(d.stderr, "写入 %s 失败：%v\n", target, err)
		return 1
	}

	rel, relErr := filepath.Rel(d.root, target)
	if relErr != nil {
		rel = target
	}
	fmt.Fprintf(d.stdout, "已生成 %s\n", rel)
	switch label {
	case "make:job":
		fmt.Fprintf(d.stdout, "接线：在 internal/module/%s/inbound/http/%s_router.go 的 RegisterTaskHandlers 里调用 Register%sTaskHandler(db)\n", module, module, name)
	case "make:event":
		fmt.Fprintf(d.stdout, "接线：在组合根构造总线后调用 service.Register%sListeners(bus)\n", name)
	}
	return 0
}

// jobSource 生成队列任务骨架：TaskType 常量 + 载荷 + handler + 注册函数。
func (deps generatorDeps) jobSource(module, name string) (string, []byte, error) {
	taskType := module + ":" + kebabCase(name)
	src := fmt.Sprintf(`package service

import (
	"context"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/queue"
)

// Task%s 是 %s 模块的异步任务类型。
const Task%s = %q

// %sPayload 是任务载荷；字段按真实业务补齐。
type %sPayload struct {
	ID uint64 `+"`json:\"id\"`"+`
}

// Register%sTaskHandler 登记任务处理器，由模块注册处调用。
func Register%sTaskHandler(db *gorm.DB) {
	queue.Register(Task%s, handle%s(db))
}

func handle%s(db *gorm.DB) queue.Handler {
	return func(ctx context.Context, raw []byte) error {
		var payload %sPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		// 用 ctx / db 执行业务；骨架阶段只校验载荷。
		return nil
	}
}
`, name, module, name, taskType, name, name, name, name, name, name, name, name)
	return "_task.go", []byte(src), nil
}

// eventSource 生成事件监听骨架。
func (deps generatorDeps) eventSource(module, name string) (string, []byte, error) {
	src := fmt.Sprintf(`package service

import (
	"context"

	"go_wp/pkg/event"
)

// %s 是 %s 模块的领域事件。事件是只读值对象，不做运行时渲染。
type %s struct {
	ID uint64 `+"`json:\"id\"`"+`
}

// Register%sListeners 在组合根把监听器挂到事件总线上。
func Register%sListeners(bus *event.Bus) {
	bus.OnSync(handle%s)
	// 需要提交后异步或崩溃可恢复时改用：
	//   bus.OnAfterCommitAsync(handle%s)
	//   bus.OnDurable(%q, handle%s)
}

func handle%s(_ context.Context, e %s) error {
	// 同步档返回 error 会中断业务并回滚；其他档只记日志。
	return nil
}
`, name, module, name, name, name, name, name, "event:"+module+":"+kebabCase(name), name, name, name)
	return "_event.go", []byte(src), nil
}

// snakeCase 把 SendMail 转成 send_mail。
func snakeCase(value string) string {
	var out strings.Builder
	for i, r := range value {
		if unicode.IsUpper(r) {
			if i > 0 {
				out.WriteByte('_')
			}
			out.WriteRune(unicode.ToLower(r))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

// kebabCase 把 SendMail 转成 send-mail。
func kebabCase(value string) string {
	return strings.ReplaceAll(snakeCase(value), "_", "-")
}
