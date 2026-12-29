package giftcardhttp

import "go_wp/pkg/modulekit"

func Manifest() modulekit.Manifest {
	return modulekit.Manifest{Name: "giftcard", Requires: []string{"user", "project"}, Tables: []string{"gift_cards", "gift_card_entries"}, I18nShards: []string{"giftcard"}}
}
func (m *Module) ModuleManifest() modulekit.Manifest { return Manifest() }
