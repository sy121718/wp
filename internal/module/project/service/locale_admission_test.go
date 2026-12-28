package projectservice_test

import (
	"errors"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/test/support"
)

func TestSaveLocalesRequiresTranslations(t *testing.T) {
	// CountByLangs 通过全局句柄查询，必须和工程服务共用同一个词库克隆。
	db := support.NewI18nTestDB(t)
	ctx := t.Context()
	var projectID string
	if err := db.Raw(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (gen_random_uuid(), '语言准入验收', '{}'::jsonb, now(), now()) RETURNING id`).Scan(&projectID).Error; err != nil {
		t.Fatal(err)
	}
	svc := projectservice.NewService(db)
	save := func(extra ...projectdto.LocaleItem) error {
		locales := []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}}
		_, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{ProjectID: projectID, Locales: append(locales, extra...)})
		return err
	}
	if err := save(); err != nil {
		t.Fatalf("有出厂词条的默认语言应可启用：%v", err)
	}
	locale := projectdto.LocaleItem{Lang: "qq-ZZ"}
	if err := save(locale); !errors.Is(err, projectservice.ErrLocaleNoTranslations) {
		t.Fatalf("新增无词条语言应被拒绝：%v", err)
	}

	var entryID int64
	if err := db.Raw(`INSERT INTO sys_i18n (item_key, lang, item_value)
		VALUES ('localeProbe', ?, '验收') RETURNING id`, locale.Lang).Scan(&entryID).Error; err != nil {
		t.Fatal(err)
	}
	if err := save(locale); err != nil {
		t.Fatalf("添加词条后应可启用：%v", err)
	}
	if result := db.Exec("UPDATE sys_i18n SET status = 0 WHERE id = ?", entryID); result.Error != nil || result.RowsAffected != 1 {
		t.Fatalf("停用测试词条失败，影响 %d 行：%v", result.RowsAffected, result.Error)
	}
	if err := save(locale); err != nil {
		t.Fatalf("词条停用后仍可保存已启用语言：%v", err)
	}
	disabled := false
	if err := save(projectdto.LocaleItem{Lang: locale.Lang, Enabled: &disabled}); err != nil {
		t.Fatalf("停用语言失败：%v", err)
	}
	if err := save(locale); !errors.Is(err, projectservice.ErrLocaleNoTranslations) {
		t.Fatalf("重新启用语言必须重新校验有效词条：%v", err)
	}
	got, err := svc.ListLocales(ctx, projectID)
	if err != nil || len(got) != 2 || got[1].Lang != locale.Lang || got[1].Enabled {
		t.Fatalf("拒绝后应维持停用状态，实际 %+v，错误 %v", got, err)
	}
}
