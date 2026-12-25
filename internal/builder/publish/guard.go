package pipeline

import (
	fmt "fmt"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"strings"

	"go_wp/pkg/builder"
)

const guardMetaVersion = 1

func BuildGuardEntries(access *builder.AccessGuardSettings, lang string) (files map[string][]byte, meta *publish.ManifestAccess, err error) {
	if access.IsPublic() {
		return nil, nil, nil
	}
	kind := access.TypeOrDefault()
	gm := publish.GuardMeta{
		Version: guardMetaVersion,
		Type:    kind,
		Lang:    lang,
	}
	if kind == builder.AccessPassword {
		gm.PasswordHash = strings.TrimSpace(access.PasswordHash)
		gm.Fingerprint = publish.GuardFingerprint(gm.PasswordHash)
	}

	metaJSON, err := json.Marshal(gm)
	if err != nil {
		return nil, nil, fmt.Errorf("序列化访问守卫元数据失败: %w", err)
	}
	return map[string][]byte{
		publish.GuardPageFileName: publish.RenderGuardPage(gm, publish.GuardBackPlaceholder, false),
		publish.GuardMetaFileName: metaJSON,
	}, &publish.ManifestAccess{Type: kind}, nil
}

func PageGuardEntries(docJSON []byte, lang string) (map[string][]byte, *publish.ManifestAccess, error) {
	page, err := builder.ParsePage(docJSON)
	if err != nil {
		return nil, nil, err
	}
	if page == nil {
		return nil, nil, fmt.Errorf("页面文档为空")
	}
	return BuildGuardEntries(page.Settings.Access, lang)
}
