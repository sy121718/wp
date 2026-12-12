package support

import (
	"testing"

	"go_wp/pkg/test/testenv"
)

func TestPGProbeUsesRealEndpoint(t *testing.T) {
	if err := testenv.ProbePostgres(localPGEndpoint()); err != nil {
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用: %v", err)
	}
}
