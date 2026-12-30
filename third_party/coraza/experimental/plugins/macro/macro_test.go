// Copyright 2023 Juan Pablo Tosso and the OWASP Coraza contributors
// SPDX-License-Identifier: Apache-2.0
// go_wp 增加动态变量读取顺序、次数和边界用例及宏展开基准。

package macro

import (
	"strings"
	"testing"

	"github.com/corazawaf/coraza/v3/collection"
	"github.com/corazawaf/coraza/v3/debuglog"
	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
	"github.com/corazawaf/coraza/v3/internal/collections"
	"github.com/corazawaf/coraza/v3/types/variables"
)

func TestNewMacro(t *testing.T) {
	_, err := NewMacro("")
	if err == nil {
		t.Errorf("expected error: %s", errEmptyData.Error())
	}

	_, err = NewMacro("some string")
	if err != nil {
		t.Errorf("unexpected error: %s", err.Error())
	}

	_, err = NewMacro("%{}")
	if err == nil {
		t.Errorf("expected error")
	}
}

func TestCompile(t *testing.T) {
	t.Run("empty data", func(t *testing.T) {
		m := &macro{}
		err := m.compile("")
		if err == nil || err.Error() != "empty macro" {
			t.Errorf("expected error: empty macro")
		}
	})

	t.Run("single percent sign", func(t *testing.T) {
		m := &macro{}
		err := m.compile("%")
		if err != nil {
			t.Errorf("single percent sign should not error")
		}
	})

	t.Run("empty braces", func(t *testing.T) {
		m := &macro{}
		err := m.compile("%{}")
		if err == nil {
			t.Errorf("expected error for empty braces")
		}
	})

	t.Run("missing key", func(t *testing.T) {
		m := &macro{}
		err := m.compile("%{tx.}")
		if err == nil {
			t.Errorf("expected error for missing key")
		}
	})

	t.Run("missing collection", func(t *testing.T) {
		m := &macro{}
		err := m.compile("%{.key}")
		if err == nil {
			t.Errorf("expected error for missing collection")
		}
	})

	t.Run("malformed macros", func(t *testing.T) {
		for _, test := range []string{
			"%{tx.count", "%{{tx.count}", "%{{tx.{count}", "something %{tx.count",
			"%{ARG_NAMES:/exec/", // Wildcard variable names are not supported
		} {
			t.Run(test, func(t *testing.T) {
				m := &macro{}
				err := m.compile(test)
				if err == nil {
					t.Fatalf("expected error")
				}

				expectedErr := "malformed variable"
				if err != nil && !strings.Contains(err.Error(), expectedErr) {
					t.Errorf("unexpected error, expected to contain %q, got %q", expectedErr, err.Error())
				}
			})
		}
	})

	t.Run("unknown variable", func(t *testing.T) {
		m := &macro{}

		err := m.compile("%{unknown_variable.x}")
		if err == nil {
			t.Fatalf("expected error")
		}

		expectedErr := "unknown variable"
		if !strings.Contains(err.Error(), expectedErr) {
			t.Errorf("unexpected error, should contain %q, got %q", expectedErr, err.Error())
		}
	})

	t.Run("unknown key", func(t *testing.T) {
		m := &macro{}

		err := m.compile("%{tx.missing_key}")
		if err != nil {
			t.Fatalf("unexpected error")
		}

		if want, have := 1, len(m.tokens); want != have {
			t.Fatalf("unexpected number of tokens: want %d, have %d", want, have)
		}

		expectedMacro := macroToken{"tx.missing_key", variables.TX, "missing_key"}
		if want, have := m.tokens[0], expectedMacro; want != have {
			t.Errorf("unexpected token: wanted %v, got %v", want, have)
		}
	})

	t.Run("valid macro", func(t *testing.T) {
		type testCase struct {
			input         string
			expectedMacro macroToken
		}
		for _, tc := range []testCase{
			{"%{tx.count}", macroToken{"tx.count", variables.TX, "count"}},
			{"%{ARGS.exec}", macroToken{"ARGS.exec", variables.Args, "exec"}},
			{"%{ARGS_GET.db[]}", macroToken{"ARGS_GET.db[]", variables.ArgsGet, "db[]"}},
		} {
			m := &macro{}
			err := m.compile(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %s", err.Error())
			}

			if len(m.tokens) != 1 {
				t.Fatalf("unexpected number of tokens: want %d, have %d", 1, len(m.tokens))
			}

			if m.tokens[0] != tc.expectedMacro {
				t.Errorf("unexpected token: want %v, have %v", tc.expectedMacro, m.tokens[0])
			}
		}
	})

	t.Run("multi variable", func(t *testing.T) {
		m := &macro{}
		err := m.compile("%{tx.id} got %{tx.count} in this transaction and as zero %{tx.0}")
		if err != nil {
			t.Errorf("unexpected error: %s", err.Error())
		}

		if want, have := 5, len(m.tokens); want != have {
			t.Fatalf("unexpected number of tokens: want %d, have %d", want, have)
		}

		expectedMacro0 := macroToken{"tx.id", variables.TX, "id"}
		if want, have := m.tokens[0], expectedMacro0; want != have {
			t.Errorf("unexpected token: want %v, have %v", want, have)
		}

		expectedMacro1 := macroToken{" got ", variables.Unknown, ""}
		if want, have := m.tokens[1], expectedMacro1; want != have {
			t.Errorf("unexpected token: want %v, have %v", want, have)
		}

		expectedMacro2 := macroToken{"tx.count", variables.TX, "count"}
		if want, have := m.tokens[2], expectedMacro2; want != have {
			t.Errorf("unexpected token: want %v, have %v", want, have)
		}

		expectedMacro3 := macroToken{" in this transaction and as zero ", variables.Unknown, ""}
		if want, have := m.tokens[3], expectedMacro3; want != have {
			t.Errorf("unexpected token: want %v, have %v", want, have)
		}

		expectedMacro4 := macroToken{"tx.0", variables.TX, "0"}
		if want, have := m.tokens[4], expectedMacro4; want != have {
			t.Errorf("unexpected token: want %v, have %v", want, have)
		}
	})
}

func TestExpand(t *testing.T) {
	t.Run("unknown variable", func(t *testing.T) {
		m := &macro{
			tokens: []macroToken{
				{"text", variables.Unknown, ""},
			},
		}

		if want, have := "text", m.Expand(nil); want != have {
			t.Errorf("unexpected expansion: want %q, have %q", want, have)
		}
	})

	// 规则输出无法验证插件回调次数。再次读取同一个键时值会变化。
	for _, tc := range []struct{ name, source, want, order string }{
		{"原样文本", "原样%文本", "原样%文本", ""},
		{"尾部未展开", "尾部%{", "尾部%{", ""},
		{"两段", "%{TX.a}!", "1!", "a"},
		{"三段", "%{TX.a}/%{TX.a}", "1/2", "aa"},
		{"四段", "=%{TX.a}:%{TX.b}", "=1:", "ab"},
		{"重复与缺失", "%{TX.a}/%{TX.b}/%{TX.a}", "1//3", "aba"},
		{"八段", strings.Repeat("=%{TX.a}", 4), "=1=2=3=4", "aaaa"},
		{"九段", strings.Repeat("=%{TX.a}", 4) + "!", "=1=2=3=4!", "aaaa"},
		{"全空", "%{TX.b}%{TX.b}", "", "bb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := NewMacro(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			values := &changingValues{}
			tx := &macroState{values: values}
			if got := m.Expand(tx); got != tc.want || values.order != tc.order || tx.misses != strings.Count(tc.order, "b") {
				t.Fatalf("展开 %q，读取顺序 %q，缺失日志 %d 次", got, values.order, tx.misses)
			}
		})
	}
}

type changingValues struct {
	collection.Collection
	order string
}

func (c *changingValues) GetFirst(key string) (string, bool) {
	c.order += key
	return string('0' + rune(len(c.order))), key != "b"
}

type macroState struct {
	plugintypes.TransactionState
	values collection.Collection
	misses int
}

func (s *macroState) Collection(variables.RuleVariable) collection.Collection { return s.values }

func (s *macroState) DebugLogger() debuglog.Logger {
	s.misses++
	return debuglog.Noop()
}

func BenchmarkExpand(b *testing.B) {
	values := collections.NewMap(variables.TX)
	values.Add("key", "REQUEST_HEADERS:Content-Type")
	values.Add("value", "application/json")
	tx := &macroState{values: values}
	for _, tc := range []struct{ name, source string }{
		{"单段", "%{TX.value}"},
		{"两段", "Header: %{TX.key}"},
		{"六段日志", "Matched Data: %{TX.value} found within %{TX.key}: %{TX.value}"},
		{"长宏", strings.Repeat("=%{TX.key}", 24)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			m, err := NewMacro(tc.source)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				m.Expand(tx)
			}
		})
	}
}
