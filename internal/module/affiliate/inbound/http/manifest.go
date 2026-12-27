package affiliatehttp

import "go_wp/pkg/modulekit"

func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "affiliate", Requires: []string{"order", "project", "user"}, Tables: []string{"affiliate_programs", "affiliate_members", "affiliate_visitors", "affiliate_attributions", "affiliate_commissions", "affiliate_commission_events", "affiliate_settlements", "affiliate_settlement_items"}, I18nShards: []string{"affiliate"}}
}
func (m *AffiliateModule) ModuleManifest() modulekit.Manifest { return Manifest() }
