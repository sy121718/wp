package unit

import (
	"context"
	"errors"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
)

type stubRetire struct {
	impact    map[string]int
	impactErr error
	retireErr error
	retired   []string
}

func (s *stubRetire) LocaleRetireImpact(_ context.Context, _, lang string) (int, error) {
	if s.impactErr != nil {
		return 0, s.impactErr
	}
	return s.impact[lang], nil
}

func (s *stubRetire) RetireLocale(_ context.Context, _, lang string) (int, error) {
	if s.retireErr != nil {
		return 0, s.retireErr
	}
	s.retired = append(s.retired, lang)
	return s.impact[lang], nil
}

func (s *stubRetire) LocaleRetireImpacts(_ context.Context, _ string, langs []string) (map[string]int, error) {
	if s.impactErr != nil {
		return nil, s.impactErr
	}
	out := make(map[string]int, len(langs))
	for _, lang := range langs {
		out[lang] = s.impact[lang]
	}
	return out, nil
}

func (s *stubRetire) RetireLocales(_ context.Context, _ string, langs []string) (int, error) {
	if s.retireErr != nil {
		return 0, s.retireErr
	}
	total := 0
	for _, lang := range langs {
		s.retired = append(s.retired, lang)
		total += s.impact[lang]
	}
	return total, nil
}

func TestSaveLocalesRequiresConfirmBeforeRetiring(t *testing.T) {
	svc, projectID := newLocaleService(t)
	ctx := context.Background()

	if _, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "en-US", SortOrder: 1},
			{Lang: "zh-CN", IsDefault: true},
		},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	stub := &stubRetire{impact: map[string]int{"en-US": 3}}
	svc.Link(projectservice.ProjectLinkDeps{LocaleRetire: stub})

	_, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales:   []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}},
	})
	if err == nil {
		t.Fatal("禁用语言未确认时应拒绝保存")
	}
	if !strings.Contains(err.Error(), "3") {
		t.Errorf("错误里应报出受影响路径数（运营据此判断代价），实际 %q", err.Error())
	}
	if len(stub.retired) != 0 {
		t.Errorf("未确认时不该真的下线任何路由，实际 %v", stub.retired)
	}

	langs, lerr := svc.EnabledLangs(ctx, projectID)
	if lerr != nil {
		t.Fatalf("读取启用语言失败: %v", lerr)
	}
	if len(langs) != 2 {
		t.Errorf("被拒绝的保存不应改动清单，实际 %v", langs)
	}

	if _, err = svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID:     projectID,
		Locales:       []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}},
		ConfirmRetire: true,
	}); err != nil {
		t.Fatalf("确认后应保存成功: %v", err)
	}
	if len(stub.retired) != 1 || stub.retired[0] != "en-US" {
		t.Errorf("应把 en-US 交给下线端口，实际 %v", stub.retired)
	}

	if _, err = svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "ja-JP", Enabled: boolPtr(false)},
			{Lang: "zh-CN", IsDefault: true},
		},
	}); err != nil {
		t.Fatalf("影响面为 0 时不应要求确认: %v", err)
	}
}

func TestSaveLocalesImpactErrorFailsClosed(t *testing.T) {
	svc, projectID := newLocaleService(t)
	ctx := context.Background()

	if _, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "zh-CN", IsDefault: true},
			{Lang: "en-US", SortOrder: 1},
		},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	boom := errors.New("impact boom")
	stub := &stubRetire{impactErr: boom}
	svc.Link(projectservice.ProjectLinkDeps{LocaleRetire: stub})

	_, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID:     projectID,
		Locales:       []projectdto.LocaleItem{{Lang: "zh-CN", IsDefault: true}},
		LangURLMode:   "all_prefix",
		ConfirmRetire: true,
	})
	if !errors.Is(err, boom) {
		t.Fatalf("影响面检查失败应拒绝保存（fail closed），实际 %v", err)
	}
	if mode, merr := svc.SiteLangURLMode(ctx, projectID); merr != nil || mode != "" {
		t.Fatalf("影响面检查失败不应修改 langURLMode，实际 mode=%q err=%v", mode, merr)
	}
	if langs, lerr := svc.EnabledLangs(ctx, projectID); lerr != nil || len(langs) != 2 {
		t.Fatalf("影响面检查失败不应修改语言清单，实际 langs=%v err=%v", langs, lerr)
	}
}

func TestSaveLocalesRetireFailureIsVisibleAndRetryable(t *testing.T) {
	svc, projectID := newLocaleService(t)
	ctx := context.Background()

	if _, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "zh-CN", IsDefault: true},
			{Lang: "en-US", SortOrder: 1},
		},
	}); err != nil {
		t.Fatalf("初始化语言清单失败: %v", err)
	}

	retireBoom := errors.New("retire failed")
	stub := &stubRetire{impact: map[string]int{"en-US": 2}, retireErr: retireBoom}
	svc.Link(projectservice.ProjectLinkDeps{LocaleRetire: stub})

	_, err := svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "zh-CN", IsDefault: true},
			{Lang: "en-US", Enabled: boolPtr(false)},
		},
		ConfirmRetire: true,
	})
	if !errors.Is(err, projectservice.ErrLocaleRetireFailed) {
		t.Fatalf("下线失败应返回 ErrLocaleRetireFailed，实际 %v", err)
	}

	// 恢复后以相同禁用清单重试，仍会识别残留激活路径并完成收尾。
	stub.retireErr = nil
	if _, err = svc.SaveLocales(ctx, &projectdto.LocalesSaveReq{
		ProjectID: projectID,
		Locales: []projectdto.LocaleItem{
			{Lang: "zh-CN", IsDefault: true},
			{Lang: "en-US", Enabled: boolPtr(false)},
		},
		ConfirmRetire: true,
	}); err != nil {
		t.Fatalf("重试下线应成功: %v", err)
	}
	if len(stub.retired) != 1 || stub.retired[0] != "en-US" {
		t.Fatalf("重试应把 en-US 交给下线端口，实际 %v", stub.retired)
	}
}
