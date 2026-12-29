package analyticsmodel

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"go_wp/pkg/rls"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PageVitalEntity 每次访问仅留一个性能快照，无用户、会话、来源或网络标识。
type PageVitalEntity struct {
	ProjectID  string    `gorm:"column:project_id;primaryKey"`
	SiteID     string    `gorm:"column:site_id;primaryKey"`
	ViewID     string    `gorm:"column:view_id;primaryKey"`
	Seq        int       `gorm:"column:seq"`
	Device     string    `gorm:"column:device"`
	Path       string    `gorm:"column:path"`
	Version    string    `gorm:"column:version"`
	LCP        *int      `gorm:"column:lcp"`
	INP        *int      `gorm:"column:inp"`
	CLS        *float64  `gorm:"column:cls"`
	CreateTime time.Time `gorm:"column:create_time"`
	UpdateTime time.Time `gorm:"column:update_time"`
}

func (PageVitalEntity) TableName() string { return "page_vitals" }

// UpsertVitals 在同一工程内按主键顺序写入。PG 单次 UPSERT 不允许重复更新同一行，
// 所以先折叠批内重复键，跨批则由条件更新防止乱序回退。首次采样日、路径、设备和版本不变。
func (m *Model) UpsertVitals(ctx context.Context, rows []PageVitalEntity) error {
	if len(rows) == 0 {
		return nil
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].ProjectID != rows[0].ProjectID {
			return errors.New("性能快照批次不能跨工程")
		}
	}
	batches := vitalBatches(rows)
	conflict := clause.OnConflict{
		Columns: []clause.Column{{Name: "project_id"}, {Name: "site_id"}, {Name: "view_id"}},
		// 即使较新的快照少报某项，也不抹去已观测的值；0 仍然可以覆盖旧值。
		DoUpdates: clause.Assignments(map[string]any{
			"seq":         clause.Column{Table: "excluded", Name: "seq"},
			"update_time": clause.Column{Table: "excluded", Name: "update_time"},
			"lcp":         gorm.Expr("COALESCE(excluded.lcp, page_vitals.lcp)"),
			"inp":         gorm.Expr("COALESCE(excluded.inp, page_vitals.inp)"),
			"cls":         gorm.Expr("COALESCE(excluded.cls, page_vitals.cls)"),
		}),
		Where: clause.Where{Exprs: []clause.Expression{clause.Expr{
			SQL: "excluded.seq > page_vitals.seq AND excluded.path = page_vitals.path AND excluded.device = page_vitals.device AND excluded.version = page_vitals.version",
		}}},
	}
	return rls.InProjectScope(ctx, m.db, rows[0].ProjectID, func(tx *gorm.DB) error {
		for _, batch := range batches {
			if len(batch) > 0 {
				if err := tx.Clauses(conflict).CreateInBatches(batch, 200).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// 每项只保留最后一次有效观测所在的快照。完整快照只写一轮，部分上报至多三轮。
// 不能把不同序号的值拼成一个新快照，否则迟到的旧指标可能越过数据库的序号检查。
func vitalBatches(rows []PageVitalEntity) [3][]*PageVitalEntity {
	slices.SortStableFunc(rows, func(a, b PageVitalEntity) int {
		return cmp.Or(cmp.Compare(a.SiteID, b.SiteID), cmp.Compare(a.ViewID, b.ViewID))
	})
	var batches [3][]*PageVitalEntity
	batches[0] = make([]*PageVitalEntity, 0, len(rows))
	for len(rows) > 0 {
		first := rows[0]
		latest := [3]int{-1, -1, -1}
		end, seq := 0, 0
		for end < len(rows) && rows[end].SiteID == first.SiteID && rows[end].ViewID == first.ViewID {
			i := end
			row := rows[i]
			end++
			if row.Seq <= seq || row.Path != first.Path || row.Device != first.Device || row.Version != first.Version {
				continue
			}
			seq = row.Seq
			if row.LCP != nil {
				latest[0] = i
			}
			if row.INP != nil {
				latest[1] = i
			}
			if row.CLS != nil {
				latest[2] = i
			}
		}
		slices.Sort(latest[:])
		round := 0
		for _, i := range slices.Compact(latest[:]) {
			if i >= 0 {
				rows[i].CreateTime = first.CreateTime
				batches[round] = append(batches[round], &rows[i])
				round++
			}
		}
		rows = rows[end:]
	}
	return batches
}

type VitalStats struct {
	Device, Path, Version string
	FirstSeen, LastSeen   time.Time
	Samples               int64
	LCPCount              int64   `gorm:"column:lcp_count"`
	INPCount              int64   `gorm:"column:inp_count"`
	CLSCount              int64   `gorm:"column:cls_count"`
	LCPP75                float64 `gorm:"column:lcp_p75"`
	INPP75                float64 `gorm:"column:inp_p75"`
	CLSP75                float64 `gorm:"column:cls_p75"`
}

// 每项独立忽略 NULL。percentile_disc 取第 ceil(0.75*n) 个观测值，不在样本间插值。
const vitalColumns = `COUNT(*) AS samples,
	COUNT(lcp) AS lcp_count, COALESCE(percentile_disc(0.75) WITHIN GROUP (ORDER BY lcp), 0) AS lcp_p75,
	COUNT(inp) AS inp_count, COALESCE(percentile_disc(0.75) WITHIN GROUP (ORDER BY inp), 0) AS inp_p75,
	COUNT(cls) AS cls_count, COALESCE(percentile_disc(0.75) WITHIN GROUP (ORDER BY cls), 0) AS cls_p75`

func (m *Model) VitalSummary(ctx context.Context, projectID, siteID string, from, to time.Time, device, path string, limit int) (devices, paths, versions []VitalStats, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&PageVitalEntity{}).Where("project_id = ? AND create_time >= ? AND create_time < ?", projectID, from, to)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		if err := q.Session(&gorm.Session{}).Select("device, " + vitalColumns).
			Group("device").Order("device").Scan(&devices).Error; err != nil {
			return err
		}
		if device != "" {
			q = q.Where("device = ?", device)
		}
		if path != "" {
			q = q.Where("strpos(path, ?) > 0", path)
		}
		if err := q.Session(&gorm.Session{}).Select("path, device, " + vitalColumns).Group("path, device").
			Order("samples DESC, path ASC, device ASC").Limit(limit).Scan(&paths).Error; err != nil {
			return err
		}
		// 只对已选站点的排行做一次批量查询。相同路径跨站合并时没有可比的版本顺序。
		if siteID == "" || len(paths) == 0 {
			return nil
		}
		keys := make([][]any, 0, len(paths))
		for _, row := range paths {
			keys = append(keys, []any{row.Path, row.Device})
		}
		ranked := q.Where("version <> '' AND (path, device) IN ?", keys).
			Select(`path, device, version, MIN(create_time) AS first_seen, MAX(create_time) AS last_seen,
				ROW_NUMBER() OVER (PARTITION BY path, device ORDER BY MIN(create_time) DESC, version) AS position, ` + vitalColumns).
			Group("path, device, version")
		return tx.Table("(?) AS ranked", ranked).Where("position <= ?", 3).
			Order("path, device, position").Scan(&versions).Error
	})
	return devices, paths, versions, err
}

func (m *Model) DeleteVitalsBefore(ctx context.Context, projectID string, cutoff time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND create_time < ?", projectID, cutoff).Delete(&PageVitalEntity{}).Error
	})
}
