package seoservice

import (
	seodto "go_wp/internal/module/seo/dto"
	"testing"
)

func TestPreserveBinding(t *testing.T) {
	opts := []seodto.PropertyOption{{ID: "visible"}}
	for _, id := range []string{"", "visible", "absent"} {
		if (len(preserveBinding(opts, id)) == 0) != (id == "absent") {
			t.Fatalf("绑定 %q 的候选状态错误", id)
		}
	}
}
