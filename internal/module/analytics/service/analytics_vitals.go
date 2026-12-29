package analyticsservice

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"

	"github.com/google/uuid"
)

const vitalsWindowDays = 28

var (
	viewIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
	clsPattern    = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,6})?$`)
)

func vitalMillis(raw string) (*int, bool) {
	if raw == "" {
		return nil, true
	}
	n, err := strconv.ParseUint(raw, 10, 31)
	if err != nil || n > 600000 {
		return nil, false
	}
	v := int(n)
	return &v, true
}

// 只保留相对站点的 pathname；对解码后的值做检查，保留浏览器原来的 URL 编码供检索。
func vitalPath(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if len(raw) > maxPathLen || !strings.HasPrefix(raw, "/") {
		return ""
	}
	path, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(path) || strings.HasPrefix(path, "//") ||
		strings.ContainsAny(path, "\\?#@") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return ""
	}
	return raw
}

func (s *Service) buildVital(req *analyticsdto.CollectReq) *analyticsmodel.PageVitalEntity {
	if !viewIDPattern.MatchString(req.ViewID) || (req.LCP == "" && req.INP == "" && req.CLS == "") {
		return nil
	}
	project, err := uuid.Parse(req.ProjectID)
	if err != nil || project == uuid.Nil {
		return nil
	}
	site, err := uuid.Parse(req.SiteID)
	if err != nil || site == uuid.Nil {
		return nil
	}
	seq, err := strconv.ParseUint(req.Seq, 10, 31)
	if err != nil || seq == 0 {
		return nil
	}
	path := vitalPath(req.Path)
	if path == "" {
		return nil
	}
	ua := strings.ToLower(strings.TrimSpace(req.UserAgent))
	if !strings.HasPrefix(ua, "mozilla/") || !(strings.Contains(ua, "applewebkit/") || strings.Contains(ua, "firefox/") || strings.Contains(ua, "chrome/")) {
		return nil
	}
	device := uaClass(ua)
	if device == "bot" {
		return nil
	}
	lcp, ok := vitalMillis(req.LCP)
	if !ok {
		return nil
	}
	inp, ok := vitalMillis(req.INP)
	if !ok {
		return nil
	}
	var cls *float64
	if req.CLS != "" {
		if !clsPattern.MatchString(req.CLS) {
			return nil
		}
		n, err := strconv.ParseFloat(req.CLS, 64)
		if err != nil || n > 100 {
			return nil
		}
		cls = &n
	}
	now := s.now().UTC()
	return &analyticsmodel.PageVitalEntity{
		ProjectID: project.String(), SiteID: site.String(), ViewID: req.ViewID, Seq: int(seq),
		Device: device, Path: path, LCP: lcp, INP: inp, CLS: cls, CreateTime: now, UpdateTime: now,
	}
}

func vitalMetric(samples int64, p75, good, moderate float64) analyticsdto.VitalsMetric {
	if samples == 0 {
		return analyticsdto.VitalsMetric{}
	}
	rating := "good"
	if p75 > moderate {
		rating = "poor"
	} else if p75 > good {
		rating = "needs-improvement"
	}
	return analyticsdto.VitalsMetric{Samples: samples, P75: p75, Rating: rating}
}

func vitalRows(stats []analyticsmodel.VitalStats) []analyticsdto.VitalsRow {
	rows := make([]analyticsdto.VitalsRow, 0, len(stats))
	for _, row := range stats {
		rows = append(rows, analyticsdto.VitalsRow{
			Device: row.Device, Path: row.Path, Samples: row.Samples,
			LCP: vitalMetric(row.LCPCount, row.LCPP75, 2500, 4000),
			INP: vitalMetric(row.INPCount, row.INPP75, 200, 500),
			CLS: vitalMetric(row.CLSCount, row.CLSP75, 0.1, 0.25),
		})
	}
	return rows
}

func (s *Service) vitalsSummary(ctx context.Context, req *analyticsdto.SummaryReq, projectID, siteID string) (*analyticsdto.SummaryResp, error) {
	device, path := strings.TrimSpace(req.VitalsDevice), strings.TrimSpace(req.VitalsPath)
	switch device {
	case "", "desktop", "mobile", "tablet":
	default:
		return nil, ErrInvalidParam
	}
	if len(path) > maxPathLen || !utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return nil, ErrInvalidParam
	}
	today := dayStart(s.now())
	from := today.AddDate(0, 0, 1-vitalsWindowDays)
	devices, paths, err := s.m.VitalSummary(ctx, projectID, siteID, from, today.AddDate(0, 0, 1), device, path, defaultPathLimit)
	if err != nil {
		return nil, err
	}
	return &analyticsdto.SummaryResp{
		ProjectID: projectID, SiteID: siteID,
		Vitals: analyticsdto.VitalsSummary{
			From: from.Format(dateLayout), To: today.Format(dateLayout), Days: vitalsWindowDays,
			Device: device, Path: path, Devices: vitalRows(devices), Paths: vitalRows(paths),
		},
	}, nil
}

// 性能快照没有日汇总水位。即使工程关闭了 PV 清理，也只保留最近 28 个 UTC 自然日。
func (s *Service) purgeVitals(ctx context.Context, today time.Time) error {
	projects, err := s.projects.List(ctx)
	if err != nil {
		return err
	}
	cutoff := today.AddDate(0, 0, 1-vitalsWindowDays)
	var result error
	for _, project := range projects {
		if err := s.m.DeleteVitalsBefore(ctx, project.ID, cutoff); err != nil {
			result = errors.Join(result, fmt.Errorf("清理工程 %s 过期性能样本: %w", project.ID, err))
		}
	}
	return result
}
