package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	texttemplate "text/template"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go_wp/config"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
)

type options struct {
	configPath string
	project    string
	draftDays  int
	jsonOut    bool
	dsn        string
}

// finding 是一条巡检结论：名称、严重度、命中数、可定位的样例行。
type finding struct {
	Name     string   `json:"name"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	Count    int64    `json:"count"`
	Samples  []string `json:"samples,omitempty"`
}

type report struct {
	Project     string    `json:"project,omitempty"`
	TotalRows   int64     `json:"totalRows"`
	Approved    int64     `json:"approvedRows"`
	DraftOnly   int64     `json:"draftOnlyRows"`
	Langs       []langRow `json:"langs"`
	LegacyTable []langRow `json:"legacyTranslation"`
	Findings    []finding `json:"findings"`
}

type langRow struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

const sampleLimit = 5

func run(opts options) error {
	db, cleanup, err := openDB(opts)
	if err != nil {
		return err
	}
	defer cleanup()

	project := strings.TrimSpace(opts.project)
	rep, err := audit(context.Background(), db, project, opts.draftDays)
	if err != nil {
		return err
	}
	if opts.jsonOut {
		out, merr := json.MarshalIndent(rep, "", "  ")
		if merr != nil {
			return merr
		}
		_, werr := os.Stdout.Write(append(out, 10))
		return werr
	}
	printReport(rep)
	return nil
}

// openDB 交巡检用的数据库句柄。
//
// 给了 -dsn 就直接连（运维只读场景不该顺带跑结构装配）；
// 否则走应用配置，但显式关掉启动期结构重放：巡检不碰结构。
func openDB(opts options) (*gorm.DB, func(), error) {
	if dsn := strings.TrimSpace(opts.dsn); dsn != "" {
		db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			return nil, nil, fmt.Errorf("连接数据库失败: %w", err)
		}
		return db, func() {
			if sqlDB, derr := db.DB(); derr == nil {
				_ = sqlDB.Close()
			}
		}, nil
	}
	if err := config.Init(opts.configPath); err != nil {
		return nil, nil, err
	}
	if v, verr := config.GetViper(); verr == nil && v != nil {
		v.Set("database.run_migrations", false)
	}
	if err := config.InitComponents(); err != nil {
		_ = config.CloseComponents()
		return nil, nil, err
	}
	db, err := database.GetDB()
	if err != nil {
		_ = config.CloseComponents()
		return nil, nil, err
	}
	return db, func() { _ = config.CloseComponents() }, nil
}

// audit 只读巡检：不写任何表，也不改任何状态。
func audit(ctx context.Context, db *gorm.DB, projectID string, draftDays int) (*report, error) {
	rep := &report{Project: projectID, Findings: make([]finding, 0, 8)}
	err := withUnrestricted(ctx, db, func(tx *gorm.DB) error {
		if err := countRows(tx, projectID, &rep.TotalRows, &rep.Approved, &rep.DraftOnly); err != nil {
			return err
		}
		langs, err := groupedCounts(tx, projectID, "SELECT lang, count(*) FROM sys_localization @@WHERE@@ GROUP BY 1 ORDER BY 2 DESC, 1")
		if err != nil {
			return err
		}
		rep.Langs = langs

		checks := []struct {
			name     string
			severity string
			message  string
			query    string
			sample   string
		}{
			{
				name: "incomplete_side", severity: "error",
				message: "已审侧或草稿侧只写了一部分伴随字段（应两侧同时为空或同时齐全）",
				query: `SELECT count(*) FROM sys_localization @@WHERE@@ AND (
					(approved_text IS NOT NULL AND (approved_source_hash IS NULL OR approved_engine IS NULL OR approved_at IS NULL))
					OR (draft_text IS NOT NULL AND (draft_source_hash IS NULL OR draft_engine IS NULL OR draft_updated_at IS NULL)))`,
			},
			{
				name: "bad_version", severity: "error",
				message: "version <= 0：乐观锁失效，条件写会永远冲突",
				query:   "SELECT count(*) FROM sys_localization @@WHERE@@ AND version <= 0",
			},
			{
				name: "empty_source_hash", severity: "error",
				message: "已审译文缺少源哈希：stale 判定与迟到回调防护都失效",
				query:   "SELECT count(*) FROM sys_localization @@WHERE@@ AND approved_text IS NOT NULL AND approved_source_hash IS NULL",
			},
			{
				name: "orphan_page", severity: "warn",
				message: "槽位指向已不存在的页面（含软删）",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN pages p ON p.id::text = l.entity_id AND p.deleted_at IS NULL
					@@WHERE@@ AND l.entity_type = 'page' AND p.id IS NULL`,
			},
			{
				name: "orphan_block", severity: "warn",
				message: "槽位指向已不存在的区块",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN blocks b ON b.id::text = l.entity_id
					@@WHERE@@ AND l.entity_type = 'block' AND b.id IS NULL`,
			},
			{
				name: "orphan_product", severity: "warn",
				message: "槽位指向已不存在的商品",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN products p ON p.id::text = l.entity_id
					@@WHERE@@ AND l.entity_type = 'product' AND p.id IS NULL`,
			},
			{
				name: "orphan_article", severity: "warn",
				message: "槽位指向已不存在的文章",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN contents c ON c.id::text = l.entity_id
					@@WHERE@@ AND l.entity_type = 'article' AND c.id IS NULL`,
			},
			{
				name: "orphan_navigation", severity: "warn",
				message: "槽位指向已不存在的导航",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN navigations n ON n.id::text = l.entity_id
					@@WHERE@@ AND l.entity_type = 'navigation' AND n.id IS NULL`,
			},
			{
				name: "orphan_presentation", severity: "warn",
				message: "槽位指向已不存在的展示实例",
				query: `SELECT count(*) FROM sys_localization l
					LEFT JOIN presentation_instances i ON i.id::text = l.entity_id AND i.deleted_at IS NULL
					@@WHERE@@ AND l.entity_type = 'presentation' AND i.id IS NULL`,
			},
			{
				name: "unknown_entity_type", severity: "warn",
				message: "实体类型不在已注册集合内",
				query: `SELECT count(*) FROM sys_localization @@WHERE@@
					AND entity_type NOT IN ('page','block','product','article','navigation','presentation')`,
			},
		}
		for _, c := range checks {
			f := finding{Name: c.name, Severity: c.severity, Message: c.message}
			q, args := withProjectFilter(c.query, projectID)
			if err := tx.Raw(q, args...).Scan(&f.Count).Error; err != nil {
				return fmt.Errorf("巡检项 %s 失败: %w", c.name, err)
			}
			rep.Findings = append(rep.Findings, f)
		}

		if draftDays > 0 {
			f := finding{
				Name: "stale_draft", Severity: "warn",
				Message: fmt.Sprintf("草稿超过 %d 天未审核（可能已废弃，需人工确认）", draftDays),
			}
			q, args := withProjectFilter(
				"SELECT count(*) FROM sys_localization @@WHERE@@ AND draft_text IS NOT NULL AND draft_updated_at < now() - make_interval(days => ?)",
				projectID)
			args = append(args, draftDays)
			if err := tx.Raw(q, args...).Scan(&f.Count).Error; err != nil {
				return fmt.Errorf("巡检项 %s 失败: %w", f.Name, err)
			}
			rep.Findings = append(rep.Findings, f)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rep, nil
}

// withUnrestricted 在单事务里关掉行级安全：巡检要跨工程看全量。
// 需要数据库超级用户或带 BYPASSRLS 的巡检角色；普通角色执行时会报权限错。
func withUnrestricted(ctx context.Context, db *gorm.DB, fn func(tx *gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL row_security = off").Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

// withProjectFilter 把 @@WHERE@@ 换成真正的过滤子句：有工程时按 project_id 限定。
// 子句首字母固定为 AND，避免调用点各写一份 WHERE。
func withProjectFilter(query, projectID string) (string, []any) {
	if strings.TrimSpace(projectID) == "" {
		return strings.ReplaceAll(query, "@@WHERE@@", " WHERE 1=1 "), nil
	}
	return strings.ReplaceAll(query, "@@WHERE@@", " WHERE project_id = ? "), []any{projectID}
}

func countRows(tx *gorm.DB, projectID string, total, approved, draftOnly *int64) error {
	q, args := withProjectFilter(`SELECT
		count(*),
		count(*) FILTER (WHERE approved_text IS NOT NULL),
		count(*) FILTER (WHERE approved_text IS NULL AND draft_text IS NOT NULL)
		FROM sys_localization @@WHERE@@`, projectID)
	return tx.Raw(q, args...).Row().Scan(total, approved, draftOnly)
}

func groupedCounts(tx *gorm.DB, projectID, query string) ([]langRow, error) {
	q, args := withProjectFilter(query, projectID)
	rows, err := tx.Raw(q, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]langRow, 0, 8)
	for rows.Next() {
		var r langRow
		if err := rows.Scan(&r.Label, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const reportTemplate = `巡检范围：{{if .Project}}{{.Project}}{{else}}全部工程{{end}}
行数：{{.TotalRows}}（已审 {{.Approved}} / 仅草稿 {{.DraftOnly}}）
语言分布：{{range .Langs}}{{.Label}}={{.Count}} {{end}}
巡检结论：{{range .Findings}}
[{{.Severity}}] {{.Name}} — {{.Message}}{{if .Count}}：{{.Count}} 处{{else}}：无{{end}}{{end}}
`

func printReport(rep *report) {
	tpl := texttemplate.Must(texttemplate.New("report").Parse(reportTemplate))
	if err := tpl.Execute(os.Stdout, rep); err != nil {
		fmt.Fprintln(os.Stderr, "输出巡检报告失败:", err)
	}
	bad := 0
	for _, f := range rep.Findings {
		if f.Severity == "error" && f.Count > 0 {
			bad++
		}
	}
	if bad > 0 {
		fmt.Fprintf(os.Stderr, "\n有 %d 项错误级问题需处理\n", bad)
	}
}
