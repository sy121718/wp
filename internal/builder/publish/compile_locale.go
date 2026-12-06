package pipeline

import (
	"context"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/i18n"
)

func LocaleCompileOptions(lang string) []builder.CompileOption {
	return []builder.CompileOption{
		builder.WithLanguage(lang),
		builder.WithTranslator(i18n.Snapshot(lang)),
	}
}

func HighlightPath(ctx context.Context, project projectcontract.ProjectReader, projectID, lang, logical string) string {
	return HighlightPathWithDefault(ctx, project, projectID, projectcontract.DefaultLocale(ctx, project, projectID), lang, logical)
}

func HighlightPathWithDefault(ctx context.Context, project projectcontract.ProjectReader, projectID, defaultLang, lang, logical string) string {
	if strings.TrimSpace(logical) == "" {
		return ""
	}
	p, err := SitePath(LangURLRuleForProjectWithDefault(ctx, project, projectID, defaultLang), lang, logical)
	if err != nil {
		return ""
	}
	return p
}
