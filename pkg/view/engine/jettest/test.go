// Copyright 2016 José Santos <henrique_1609@me.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package jettest

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
)

func RunWithSet(t *testing.T, set *jet.Set, variables jet.VarMap, context any, testName, testExpected string) {
	t.Helper()
	tt, err := set.GetTemplate(testName)
	if err != nil {
		t.Errorf("Error parsing templates for test %s: %v", testName, err)
		return
	}
	RunWithTemplate(t, tt, variables, context, testExpected)
}

func RunWithTemplate(t *testing.T, tt *jet.Template, variables jet.VarMap, context any, testExpected string) {
	t.Helper()
	// 直接在当前用例中执行，避免二次匹配 -run 和 -skip 时遗漏模板求值。
	var buf bytes.Buffer
	if err := tt.Execute(&buf, variables, context); err != nil {
		t.Errorf("JetTest(%s) 模板执行失败：%v", tt.Name, err)
		return
	}
	result := strings.ReplaceAll(buf.String(), "\r\n", "\n")
	if result != testExpected {
		t.Errorf("JetTest(%s) 期望 %q，实际 %q", tt.Name, testExpected, result)
	}
}
