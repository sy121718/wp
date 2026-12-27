package aiservice

import (
	"context"
	"errors"
	"path"
	"strings"
	"unicode/utf8"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/httpclient/ssrf"
	"go_wp/pkg/skillrepo"
)

// PreviewExpert 仅生成供本人检查的未保存表单。远端资料无权决定权限、基础角色、技能或自动启用。
func (s *Service) PreviewExpert(ctx context.Context, uid int64, req aidto.ExpertImportReq) (*ExpertManager, error) {
	out, err := s.ExpertManager(ctx, uid, req.ManagerScope)
	if err != nil {
		return nil, err
	}
	out.Source = strings.TrimSpace(req.URL)
	if (out.Source == "") == (strings.TrimSpace(req.Markdown) == "") {
		return nil, aienums.Err(aienums.ErrExpertImport)
	}
	if out.Source == "" {
		out.Pasted = true
		if err := fillExpertPreview(out, &skillrepo.MarkdownSource{Text: req.Markdown}); err != nil {
			return nil, err
		}
		return out, nil
	}
	md, err := skillrepo.ReadMarkdown(ctx, out.Source)
	if err != nil {
		if errors.Is(err, ssrf.ErrForbidden) {
			return nil, aienums.Err(aienums.ErrExpertDenied)
		}
		if errors.Is(err, skillrepo.ErrInvalid) || errors.Is(err, skillrepo.ErrLimit) {
			return nil, aienums.Err(aienums.ErrExpertImport)
		}
		return nil, errors.Join(aienums.Err(aienums.ErrExpertFetch), err)
	}
	if md.File == "" {
		out.Truncated = md.Truncated
		for _, item := range md.Files {
			out.Files = append(out.Files, aidto.ExpertFile(item))
		}
		return out, nil
	}
	if err := fillExpertPreview(out, md); err != nil {
		return nil, err
	}
	return out, nil
}

func fillExpertPreview(out *ExpertManager, md *skillrepo.MarkdownSource) error {
	if len(md.Text) > skillrepo.MaxMarkdownBytes || !utf8.ValidString(md.Text) || strings.ContainsRune(md.Text, 0) {
		return aienums.Err(aienums.ErrExpertImport)
	}
	raw := strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(md.Text, "\r\n", "\n"), "\ufeff"))
	name := ""
	if md.File != "" {
		name = strings.TrimSuffix(path.Base(md.File), path.Ext(md.File))
	}
	if header, ok := strings.CutPrefix(raw, "---\n"); ok {
		meta, body, ok := strings.Cut(header, "\n---\n")
		if !ok {
			return aienums.Err(aienums.ErrExpertImport)
		}
		for line := range strings.SplitSeq(meta, "\n") {
			if key, value, ok := strings.Cut(line, ":"); ok && key == "name" {
				if n := strings.Trim(strings.TrimSpace(value), "'\""); n != "" {
					name = n
				}
			}
		}
		raw = strings.TrimSpace(body)
	}
	if name == "" {
		heading, _, _ := strings.Cut(raw, "\n")
		name = strings.TrimSpace(strings.TrimLeft(heading, "#"))
	}
	if raw == "" {
		return aienums.Err(aienums.ErrExpertImport)
	}
	if RedactSensitiveText(raw) != raw || RedactSensitiveText(name) != name || unsafeExpertText.MatchString(name) || unsafeExpertText.MatchString(raw) {
		return aienums.Err(aienums.ErrExpertUnsafe)
	}
	n, b := []rune(name), []rune(raw)
	out.Truncated = len(b) > 12000 || len(n) > 60
	out.Preview = &aidto.ExpertProfile{Name: string(n[:min(len(n), 60)]), Instructions: string(b[:min(len(b), 12000)]), Base: "researcher"}
	return nil
}
