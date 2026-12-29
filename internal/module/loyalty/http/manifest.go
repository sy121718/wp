package loyaltyhttp

import "go_wp/pkg/modulekit"

func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "loyalty", Requires: []string{"order", "project", "user"}, Tables: []string{"loyalty_policies", "loyalty_accounts", "loyalty_lots", "loyalty_ledger", "loyalty_redemptions"}, I18nShards: []string{"loyalty"}}
}
func (m *LoyaltyModule) ModuleManifest() modulekit.Manifest { return Manifest() }
