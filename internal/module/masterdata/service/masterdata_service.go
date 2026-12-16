package masterdataservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	masterdatamodel "go_wp/internal/module/masterdata/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

const (
	defaultPageSize = 20
	maxPageSize     = 200

	maxFieldValueLen = 4000

	truncatedSuffix = "…（已截断）"
)

type Service struct {
	m       *masterdatamodel.Model
	project projectcontract.ProjectResolver
}

func NewService(db *gorm.DB, project projectcontract.ProjectResolver) *Service {
	return &Service{m: masterdatamodel.NewModel(db), project: project}
}

var _ masterdatacontract.MasterDataService = (*Service)(nil)

type queryArgs struct {
	filter masterdatamodel.ChangeFilter
	page   int
	size   int
}

func mergeMasterDataStrings(single string, list []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(list)+1)
	if v := strings.TrimSpace(single); v != "" {
		seen[v] = struct{}{}
		out = append(out, v)
	}
	for _, raw := range list {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func (s *Service) resolveQuery(ctx context.Context, projectID, entityType string, entityTypes []string, entityID, field, action string, actions []string,
	keyword, operatorID, since, until string, page, size int) (args queryArgs, err error) {
	types := mergeMasterDataStrings(entityType, entityTypes)
	entityID = strings.TrimSpace(entityID)
	actList := mergeMasterDataStrings(action, actions)
	for _, et := range types {
		if !masterdataenums.IsValidEntityType(et) {
			return args, masterdataenums.Err(masterdataenums.ErrEntityTypeInvalid)
		}
	}
	for _, a := range actList {
		if !masterdataenums.IsValidAction(a) {
			return args, masterdataenums.Err(masterdataenums.ErrActionInvalid)
		}
	}
	if entityID != "" {
		if _, perr := uuid.Parse(entityID); perr != nil {
			return args, masterdataenums.Err(masterdataenums.ErrInvalidParam)
		}
	}
	sinceTime, terr := parseSince(since)
	if terr != nil {
		return args, terr
	}
	untilTime, terr := parseUntil(until)
	if terr != nil {
		return args, terr
	}
	if sinceTime != nil && untilTime != nil && !sinceTime.Before(*untilTime) {
		return args, masterdataenums.Err(masterdataenums.ErrTimeRangeInvalid)
	}
	resolvedProject, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return args, err
	}
	var singleType, singleAction string
	if len(types) == 1 {
		singleType = types[0]
	}
	if len(actList) == 1 {
		singleAction = actList[0]
	}
	args = queryArgs{
		filter: masterdatamodel.ChangeFilter{
			ProjectID: resolvedProject, EntityType: singleType, EntityTypes: types, EntityID: entityID,
			Field: strings.TrimSpace(field), Action: singleAction, Actions: actList,
			Keyword: strings.TrimSpace(keyword), OperatorID: strings.TrimSpace(operatorID),
			Since: sinceTime, Until: untilTime,
		},
		page: normalizePage(page),
		size: normalizeSize(size),
	}
	return args, nil
}

func (s *Service) resolveProjectID(ctx context.Context, projectID string) (id string, err error) {
	missingErr := masterdataenums.Err(masterdataenums.ErrProjectRequired)
	if s == nil {
		return "", missingErr
	}
	return projectcontract.Resolve(ctx, s.project, projectID, missingErr)
}

func normalizePage(page int) int {
	return pagination.NormalizePaging(page, defaultPageSize, defaultPageSize, maxPageSize).Page
}

func normalizeSize(size int) int {
	return pagination.NormalizePaging(1, size, defaultPageSize, maxPageSize).Size
}

func parseTimeValue(raw string) (t *time.Time, dateOnly bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false, nil
	}
	if parsed, perr := time.Parse(time.RFC3339, raw); perr == nil {
		utc := parsed.UTC()
		return &utc, false, nil
	}
	if parsed, perr := time.ParseInLocation("2006-01-02 15:04:05", raw, time.UTC); perr == nil {
		utc := parsed.UTC()
		return &utc, false, nil
	}
	if parsed, perr := time.ParseInLocation("2006-01-02", raw, time.UTC); perr == nil {
		utc := parsed.UTC()
		return &utc, true, nil
	}
	return nil, false, masterdataenums.Err(masterdataenums.ErrInvalidParam)
}

func parseSince(raw string) (t *time.Time, err error) {
	t, _, err = parseTimeValue(raw)
	return t, err
}

func parseUntil(raw string) (t *time.Time, err error) {
	parsed, dateOnly, perr := parseTimeValue(raw)
	if perr != nil || parsed == nil {
		return parsed, perr
	}
	if dateOnly {
		next := parsed.AddDate(0, 0, 1)
		return &next, nil
	}
	return parsed, nil
}
