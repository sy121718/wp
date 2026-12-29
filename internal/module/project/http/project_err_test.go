package projecthttp

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	projectenums "go_wp/internal/module/project/enums"
	service "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

func TestProjectFailureFacts(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		fallback string
		want     int
		wantKey  string
	}{
		{"主题不存在→404", service.ErrThemeNotFound, projectenums.ErrThemeInternal, http.StatusNotFound, projectenums.ErrThemeNotFound},
		{"工程不存在→404", service.ErrProjectNotFound, projectenums.ErrProjectInternal, http.StatusNotFound, projectenums.ErrProjectNotFound},
		{"主题名为空→400", service.ErrThemeNameRequired, projectenums.ErrThemeInternal, http.StatusBadRequest, projectenums.ErrThemeNameRequired},
		{"主题重名→400", service.ErrThemeDuplicateName, projectenums.ErrThemeInternal, http.StatusBadRequest, projectenums.ErrThemeDuplicateName},
		{"缺工程 ID→400", service.ErrThemeProjectIDEmpty, projectenums.ErrThemeInternal, http.StatusBadRequest, projectenums.ErrThemeProjectIDEmpty},
		{"主题设置非法→400", service.ErrInvalidThemeSettings, projectenums.ErrThemeInternal, http.StatusBadRequest, projectenums.ErrInvalidThemeSettings},

		{"需显式工程→400", service.ErrThemeProjectRequired, projectenums.ErrThemeInternal, http.StatusBadRequest, projectenums.ErrProjectRequired},
		{"工程名非法→400", service.ErrInvalidName, projectenums.ErrProjectInternal, http.StatusBadRequest, projectenums.ErrInvalidName},
		{"设置非 JSON→400", service.ErrInvalidSettings, projectenums.ErrProjectInternal, http.StatusBadRequest, projectenums.ErrInvalidSettings},
		{"参数无效→400", service.ErrInvalidParam, projectenums.ErrProjectInternal, http.StatusBadRequest, projectenums.ErrInvalidParam},

		{"驱动原文→主题归口", errors.New("pq: connection refused"), projectenums.ErrThemeInternal, http.StatusInternalServerError, projectenums.ErrThemeInternal},
		{"驱动原文→设置归口", errors.New("pq: connection refused"), projectenums.ErrProjectInternal, http.StatusInternalServerError, projectenums.ErrProjectInternal},
		{"nil→归口", nil, projectenums.ErrThemeInternal, http.StatusInternalServerError, projectenums.ErrThemeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.err
			if err != nil {
				err = fmt.Errorf("private context: %w", err)
			}
			result := projectFailure(err, tc.fallback)
			status, key := web.ErrorStatus(result), facing.KeyOf(result)
			if status != tc.want {
				t.Errorf("状态码 = %d, 期望 %d", status, tc.want)
			}
			if key != tc.wantKey {
				t.Errorf("归口 key = %q, 期望 %q", key, tc.wantKey)
			}
		})
	}
}

func TestProjectWriteTextKeysCoverStatusTextOutputs(t *testing.T) {
	sentinels := []error{
		service.ErrThemeNotFound, service.ErrProjectNotFound,
		service.ErrThemeNameRequired,
		service.ErrThemeDuplicateName, service.ErrThemeProjectIDEmpty,
		service.ErrInvalidThemeSettings, service.ErrThemeProjectRequired,
		service.ErrInvalidName, service.ErrInvalidSettings, service.ErrInvalidParam,
		service.ErrLocaleNoTranslations,
	}
	registered := make(map[string]bool, len(projectWriteTextKeys))
	for _, k := range projectWriteTextKeys {
		registered[k] = true
	}

	for _, fallback := range []string{projectenums.ErrThemeInternal, projectenums.ErrProjectInternal} {
		if !registered[fallback] {
			t.Errorf("归口文案 %q 不在 projectWriteTextKeys 里：装载失败降级渲染的提示会显示裸 key", fallback)
		}
		key := facing.KeyOf(projectenums.Err(fallback))
		if !registered[key] {
			t.Errorf("判定表产物 %q（fallback=%s）不在 projectWriteTextKeys 里", key, fallback)
		}
	}
	for _, err := range sentinels {
		for _, fallback := range []string{projectenums.ErrProjectInternal, projectenums.ErrThemeInternal} {
			key := facing.KeyOf(projectFailure(err, fallback))
			if !registered[key] {
				t.Errorf("判定表产物 %q（err=%v）不在 projectWriteTextKeys 里", key, err)
			}
		}
	}
}

func TestLocaleFailureFacts(t *testing.T) {
	for _, tc := range []struct {
		err    error
		key    string
		status int
	}{
		{service.ErrLocaleInvalid, projectenums.ErrLocaleInvalid, 400},
		{service.ErrLocaleStateChanged, projectenums.ErrLocaleInvalid, 409},
		{service.ErrProjectNotFound, projectenums.ErrProjectNotFound, 404},
		{&service.LocaleRetireNeededError{Langs: []string{"en", "fr"}, Total: 3}, projectenums.ErrLocaleRetireNeeded + "|en、fr|3", 409},
		{&service.LocaleRetireFailedError{Langs: []string{"fr"}, Err: errors.New("private")}, projectenums.ErrLocaleRetireFailed + "|fr", 500},
		{errors.New("private"), projectenums.ErrProjectInternal, 500},
	} {
		err := saveSiteLocalesErr(fmt.Errorf("private: %w", tc.err))
		fact, ok := facing.FactOf(err)
		if !ok || fact.Key != tc.key || fact.Fallback == "" || web.ErrorStatus(err) != tc.status {
			t.Errorf("%v: %+v", tc.err, fact)
		}
	}
}

func TestProjectFailurePreservesBodyLimit(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &http.MaxBytesError{Limit: 1})
	for _, fallback := range []string{projectenums.ErrProjectInternal, projectenums.ErrThemeInternal} {
		if got := projectFailure(err, fallback); got != err || web.ErrorStatus(got) != 413 {
			t.Fatal(got)
		}
	}
}
