package adminctx

import "testing"

func TestContextKeyLiterals(t *testing.T) {
	if NavTreeKey != "nav_tree" {
		t.Fatal("导航上下文键漂移")
	}
}
