package productservice_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
)

// 未指定商品配置时使用业务默认值。
type settingsProjectStub struct {
	projectcontract.ProjectWithSettings
}

func (settingsProjectStub) GetModuleSettings(context.Context, string, string) (json.RawMessage, error) {
	return nil, nil
}

// catalogProjectStub 给公开目录用例提供工程端口：List 交工程行，
// DefaultLocale 复刻 projectcontract.DefaultLocale 实际调用的那个方法。
type catalogProjectStub struct {
	settingsProjectStub
	rows        []projectdto.ProjectResp
	defaultLang string
}

func (s catalogProjectStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.rows, nil
}

func (s catalogProjectStub) DefaultLocale(context.Context, string) (string, error) {
	return s.defaultLang, nil
}

// ResolveProjectID 复刻真实工程解析的「显式 id 原样返回」分支：
// 公开目录在 pageSize 缺省时会读工程设置，解析工程是它的必经步骤。
func (s catalogProjectStub) ResolveProjectID(_ context.Context, id string) (string, error) {
	if id != "" {
		return id, nil
	}
	if len(s.rows) > 0 {
		return s.rows[0].ID, nil
	}
	return "", nil
}

func newCatalogProjectStub(projectID, defaultLang string) catalogProjectStub {
	return catalogProjectStub{
		rows:        []projectdto.ProjectResp{{ID: projectID, Name: "目录工程"}},
		defaultLang: defaultLang,
	}
}

// ensureDefaultTestSite 确保测试工程下存在唯一的默认站点，重复调用复用同一站点。
func ensureDefaultTestSite(t *testing.T, db *gorm.DB, projectID string) string {
	t.Helper()
	var siteID string
	if err := db.Raw("SELECT id FROM sites WHERE project_id = ? AND is_default = true LIMIT 1", projectID).Scan(&siteID).Error; err != nil {
		t.Fatalf("查询默认站点失败：%v", err)
	}
	if siteID != "" {
		return siteID
	}
	siteID = uuid.NewString()
	if err := db.Exec(
		"INSERT INTO sites (id, project_id, code, name, status, is_default, create_time, update_time) "+
			"VALUES (?, ?, 'default', '默认站点', 'active', true, now(), now())",
		siteID, projectID).Error; err != nil {
		t.Fatalf("插入默认站点失败：%v", err)
	}
	return siteID
}

// seedCatalogPublication 造一条真实发布链：默认站点 → 投放关系 → 模板 → 模板版本 → 实例 → 快照 → 产物 → 语言激活行。
// artifactPath 传空串表示「有实例但没有产物」，pathOverride 非 nil 时用它写 active_path
// （用来造全空白路径），两者互不影响。
func seedCatalogPublication(t *testing.T, db *gorm.DB, projectID, entityType, entityID, role, lang, artifactPath, urlPath string) {
	t.Helper()
	if urlPath == "" {
		urlPath = "/seed/" + entityID
	}
	siteID := ensureDefaultTestSite(t, db, projectID)
	if err := db.Exec(
		"INSERT INTO site_publish_targets (project_id, site_id, entity_type, entity_id, enabled, create_time, update_time) "+
			"VALUES (?, ?, ?, ?, true, now(), now()) "+
			"ON CONFLICT (site_id, entity_type, entity_id) DO UPDATE SET enabled = true, update_time = now()",
		projectID, siteID, entityType, entityID).Error; err != nil {
		t.Fatalf("插入站点投放关系失败：%v", err)
	}
	templateID := uuid.NewString()
	versionID := uuid.NewString()
	if err := db.Exec(
		"INSERT INTO content_templates (id, project_id, name, entity_type, draft_document, create_time, update_time) "+
			"VALUES (?, ?, '目录模板', ?, '{}'::jsonb, now(), now())",
		templateID, projectID, entityType).Error; err != nil {
		t.Fatalf("插入目录模板失败：%v", err)
	}
	if err := db.Exec(
		"INSERT INTO content_template_versions (id, template_id, version, document, source_hash, created_by, create_time) "+
			"VALUES (?, ?, 1, '{}'::jsonb, 'hash', ?, now())",
		versionID, templateID, uuid.NewString()).Error; err != nil {
		t.Fatalf("插入目录模板版本失败：%v", err)
	}
	instanceID := uuid.NewString()
	if err := db.Exec(
		"INSERT INTO presentation_instances (id, project_id, site_id, entity_type, entity_id, instance_role, url_path, template_id, create_time, update_time) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, now(), now())",
		instanceID, projectID, siteID, entityType, entityID, role, urlPath, templateID).Error; err != nil {
		t.Fatalf("插入发布实例失败：%v", err)
	}
	snapshotID := uuid.NewString()
	if err := db.Exec(
		"INSERT INTO document_snapshots (id, presentation_instance_id, source_template_version_id, source_entity_revision_id, document, create_time) "+
			"VALUES (?, ?, ?, ?, '{}'::jsonb, now())",
		snapshotID, instanceID, versionID, uuid.NewString()).Error; err != nil {
		t.Fatalf("插入文档快照失败：%v", err)
	}
	var artifactID any
	if artifactPath != "" {
		id := uuid.NewString()
		if err := db.Exec(
			"INSERT INTO presentation_artifacts (id, presentation_instance_id, snapshot_id, version, source_hash, "+
				"build_input_hash, artifact_provider, artifact_key, artifact_hash, compiler_version, registry_version, "+
				"manifest, lang, created_by, create_time) "+
				"VALUES (?, ?, ?, 1, 'src', 'in', 'local', ?, 'hash', 'v1', 'v1', '{}'::jsonb, ?, ?, now())",
			id, instanceID, snapshotID, artifactPath, lang, uuid.NewString()).Error; err != nil {
			t.Fatalf("插入发布产物失败：%v", err)
		}
		artifactID = id
	}
	if err := db.Exec(
		"INSERT INTO presentation_publications (presentation_id, lang, active_path, artifact_id, artifact_hash, published_at, update_time) "+
			"VALUES (?, ?, ?, ?, 'hash', now(), now())",
		instanceID, lang, artifactPath, artifactID).Error; err != nil {
		t.Fatalf("插入发布语言行失败：%v", err)
	}
}
