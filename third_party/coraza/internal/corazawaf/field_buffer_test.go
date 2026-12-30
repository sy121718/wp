// Copyright 2022 Juan Pablo Tosso and the OWASP Coraza contributors
// Copyright 2024 Juan Pablo Tosso and the OWASP Coraza contributors
// Copyright 2026 Juan Pablo Tosso and the OWASP Coraza contributors
// SPDX-License-Identifier: Apache-2.0
// go_wp 从 transaction_test.go、transaction_repeated_headers_test.go 和 rule_test.go
// 提取字段、快照及重复请求头用例，补充规则临时缓冲的复用和重入检查。

package corazawaf

import (
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"github.com/corazawaf/coraza/v3/debuglog"
	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
	"github.com/corazawaf/coraza/v3/internal/corazarules"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/corazawaf/coraza/v3/types/variables"
)

func TestFieldBufferTransactionReset(t *testing.T) {
	// 上游 v3.9.0 记录 36 个字段，本地增加 fields、fieldsInUse、matches 和 targets。
	if got := reflect.TypeFor[Transaction]().NumField(); got != 40 {
		t.Fatalf("交易对象有 %d 个字段，增删字段时需检查归还与再借用逻辑", got)
	}

	waf := NewWAF()
	tx := waf.NewTransaction()
	tx.matchedRules = append(tx.matchedRules, &corazarules.MatchedRule{
		Rule_: &corazarules.RuleMetadata{
			ID_: 1234,
		},
	})
	// 模拟插件异常退出，验证归还时已断开引用，调用方持有的结果仍有效。
	snapshot := tx.MatchedRules()
	tx.fieldsInUse = true
	tx.fields.Single(variables.RequestHeaders, "header", "value")

	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
	if tx.matchedRules != nil || tx.fieldsInUse || !reflect.ValueOf(tx.fields).IsZero() {
		t.Fatal("归还时仍持有上次查询或匹配结果")
	}
	if len(snapshot) != 1 || snapshot[0] == nil || snapshot[0].Rule().ID() != 1234 {
		t.Fatal("归还时修改了先前取得的结果")
	}
}

func TestFieldBufferSnapshots(t *testing.T) {
	for _, n := range []int{1, 12, 13} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			tx := NewWAF().NewTransaction()
			for i := range n {
				tx.AddGetRequestArgument("item", strconv.Itoa(i))
			}
			for _, params := range []ruleVariableParams{
				{Variable: variables.ArgsGet},
				{Variable: variables.ArgsGet, KeyStr: "item"},
				{Variable: variables.ArgsGetNames, KeyRx: regexp.MustCompile("^item$")},
				{Variable: variables.ArgsGet, Count: true},
			} {
				held := tx.GetField(params)
				got := tx.getField(params, &tx.fields)
				if !reflect.DeepEqual(got, held) {
					t.Fatalf("临时结果与公开查询不一致，参数 %v", params)
				}
				tx.fields.Reset()
				if len(held) == 0 || held[0].Value() == "" {
					t.Fatalf("工作区归还后独立快照丢失，参数 %v", params)
				}
			}
			if err := tx.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFieldBufferJoinedHeaders(t *testing.T) {
	tests := map[string]struct {
		lines  [][2]string
		params ruleVariableParams
		want   []string
	}{
		"one line": {
			lines:  [][2]string{{"Referer", "a /*"}},
			params: ruleVariableParams{Variable: variables.RequestHeaders, KeyStr: "referer"},
			want:   []string{"a /*"},
		},
		"two lines": {
			lines:  [][2]string{{"Referer", "a /*"}, {"Referer", "*/ b"}},
			params: ruleVariableParams{Variable: variables.RequestHeaders, KeyStr: "referer"},
			want:   []string{"a /*", "*/ b", "a /*, */ b"},
		},
		"key regex": {
			lines:  [][2]string{{"Referer", "a /*"}, {"Referer", "*/ b"}},
			params: ruleVariableParams{Variable: variables.RequestHeaders, KeyRx: regexp.MustCompile("^ref")},
			want:   []string{"a /*", "*/ b", "a /*, */ b"},
		},
		"count stays the lines received": {
			lines:  [][2]string{{"Referer", "a /*"}, {"Referer", "*/ b"}},
			params: ruleVariableParams{Variable: variables.RequestHeaders, KeyStr: "referer", Count: true},
			want:   []string{"2"},
		},
		"exception removes joined value too": {
			lines: [][2]string{{"Referer", "a /*"}, {"Referer", "*/ b"}},
			params: ruleVariableParams{
				Variable:   variables.RequestHeaders,
				KeyStr:     "referer",
				Exceptions: []ruleVariableException{{KeyStr: "referer"}},
			},
			want: []string{},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tx := NewWAF().NewTransaction()
			for _, l := range tc.lines {
				tx.AddRequestHeader(l[0], l[1])
			}
			tx.ProcessRequestHeaders()
			held := tx.GetField(tc.params)
			if !reflect.DeepEqual(tx.getField(tc.params, &tx.fields), held) {
				t.Fatal("临时结果和独立头部快照不同")
			}
			tx.fields.Reset()
			if err := tx.Close(); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, m := range held {
				got = append(got, m.Value())
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("得到 %q，预期 %q", got, tc.want)
			}
		})
	}
}

type fieldBufferProbe struct{ inner *Rule }

func (o fieldBufferProbe) Evaluate(state plugintypes.TransactionState, _ string) bool {
	tx := state.(*Transaction)
	if o.inner == nil {
		return false
	}
	o.inner.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	return true
}

// 规则配置无法触发自定义算子内的 Go 重入，须验证外层临时结果和命中快照的所有权。
func TestFieldBufferReentry(t *testing.T) {
	tx := NewWAF().NewTransaction()
	tx.AddGetRequestArgument("a", "one")
	tx.AddGetRequestArgument("b", "two")
	inner, outer := NewRule(), NewRule()
	if err := inner.AddVariable(variables.RequestMethod, "", false); err != nil {
		t.Fatal(err)
	}
	inner.SetOperator(fieldBufferProbe{}, "inner", "")
	if err := outer.AddVariable(variables.ArgsGet, "", false); err != nil {
		t.Fatal(err)
	}
	outer.SetOperator(fieldBufferProbe{inner}, "nested", "")
	var matched multiphaseMatches
	got := outer.doEvaluate(debuglog.Noop(), types.PhaseRequestHeaders, tx, &matched, 0, tx.transformationCache)
	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Key() != "a" || got[0].Value() != "one" || got[1].Key() != "b" || got[1].Value() != "two" {
		t.Fatalf("重入后外层匹配结果被覆盖，得到 %v", got)
	}
}

func TestFieldFilterCountsAndMultiMatch(t *testing.T) {
	tx := NewWAF().NewTransaction()
	defer closeMatchTransaction(t, tx)
	tx.AddGetRequestArgument("item", "a")
	tx.AddGetRequestArgument("item", "b")
	tx.AddGetRequestArgument("other", "c")
	for _, tc := range []struct{ selector, exclude, want string }{
		{"", "", "3"}, {"item", "", "2"}, {"missing", "", "0"},
		{"", "item", "3"}, {"item", "item", "0"}, {"other", "item", "1"},
	} {
		rv := ruleVariableParams{Variable: variables.ArgsGet, KeyStr: tc.selector, Count: true}
		if tc.exclude != "" {
			rv.Exceptions = []ruleVariableException{{KeyStr: tc.exclude}}
		}
		if got := tx.GetField(rv); len(got) != 1 || got[0].Value() != tc.want {
			t.Fatalf("计数 %v 的结果错误，得到 %v", tc, got)
		}
	}
	r := matchBufferRule(t, 99)
	r.MultiMatch = true
	var calls []string
	r.SetOperator(matchBufferOperator(func(_ *Transaction, s string) bool { calls = append(calls, s); return true }), "test", "")
	r.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	if len(calls) != 2 || calls[0] != "a" || calls[1] != "b" || len(tx.matchedRules) != 1 || len(tx.matchedRules[0].MatchedDatas()) != 2 {
		t.Fatalf("无转换规则的多次匹配或调用顺序异常，得到 %v", calls)
	}
}
