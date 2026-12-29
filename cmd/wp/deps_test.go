package main

import (
	"os"
	"strings"
	"testing"
)

func TestDepsArguments(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		name   string
		usedBy bool
	}{
		{[]string{"customer"}, "customer", false},
		{[]string{"order", "--used-by"}, "order", true},
		{[]string{"--used-by", "order"}, "order", true},
	} {
		name, usedBy, err := parseDeps(tc.args)
		if err != nil || name != tc.name || usedBy != tc.usedBy {
			t.Errorf("参数 %v 解析为 %q、usedBy=%v，错误 %v", tc.args, name, usedBy, err)
		}
	}
}

func TestDepsHelpAndInvalidArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"-h"}, 0},
		{[]string{"order", "--help"}, 0},
		{nil, 2},
		{[]string{"--used-by"}, 2},
		{[]string{"../order"}, 2},
		{[]string{"order", "customer"}, 2},
		{[]string{"--write", "order"}, 2},
		{[]string{"order", "--write"}, 2},
	} {
		runner := &fakeRunner{}
		d, stdout, stderr := newTestDispatcher(t, runner)
		code := d.Execute(t.Context(), append([]string{"deps"}, tc.args...))
		if code != tc.code || len(runner.calls) != 0 {
			t.Errorf("参数 %v，退出码 %d，调用 %v", tc.args, code, runner.calls)
		}
		if code == 0 {
			if !strings.Contains(stdout.String(), "deps <module> [--used-by]") || stderr.Len() != 0 {
				t.Errorf("帮助输出 %q，错误 %q", stdout, stderr)
			}
		} else if stdout.Len() != 0 || !strings.Contains(stderr.String(), "wp deps") {
			t.Errorf("错误参数 %v 应提示用法，实际 %q", tc.args, stderr)
		}
	}
}

func TestDepsReportsMissingRoutesWithoutWriting(t *testing.T) {
	runner := &fakeRunner{}
	d, stdout, stderr := newTestDispatcher(t, runner)
	code := d.Execute(t.Context(), []string{"deps", "customer"})
	if code != 1 || !strings.Contains(stderr.String(), "customer") || stdout.Len() != 0 || len(runner.calls) != 0 {
		t.Fatalf("缺少主路由时应直接报告错误，退出码 %d，输出 %q，错误 %q，调用 %v", code, stdout, stderr, runner.calls)
	}
	if files, err := os.ReadDir(d.root); err != nil || len(files) != 0 {
		t.Fatalf("查询不得在项目中写入，文件 %v，错误 %v", files, err)
	}
}
