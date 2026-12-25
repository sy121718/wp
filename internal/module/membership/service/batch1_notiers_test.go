package membershipservice

import "testing"

func TestBatch1NoTiersGenPreventsStaleNegativeCache(t *testing.T) {
	s := &Service{}
	genBefore := s.currentNoTiersGen("p-1")
	s.invalidateTierCache("p-1")
	s.markNoTiers("p-1", genBefore)
	if s.hasNoTiersCached("p-1") {
		t.Fatal("代次已递增后，旧 Resolve 不得回写 noTiersCache")
	}
	genNow := s.currentNoTiersGen("p-1")
	s.markNoTiers("p-1", genNow)
	if !s.hasNoTiersCached("p-1") {
		t.Fatal("同代次写入应生效")
	}
}
