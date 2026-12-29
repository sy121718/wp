package seomodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	seoenums "go_wp/internal/module/seo/enums"
	"go_wp/pkg/rls"
)

// CrawlRun 是一次受限抓取的批次事实。
type CrawlRun struct {
	ID            int64      `gorm:"column:id;primaryKey"`
	ProjectID     string     `gorm:"column:project_id"`
	StartURL      string     `gorm:"column:start_url"`
	Status        string     `gorm:"column:status"`
	MaxPages      int        `gorm:"column:max_pages"`
	MaxDepth      int        `gorm:"column:max_depth"`
	PagesFetched  int        `gorm:"column:pages_fetched"`
	FindingsCount int        `gorm:"column:findings_count"`
	Error         string     `gorm:"column:error"`
	Evidence      RawJSON    `gorm:"column:evidence;type:jsonb"`
	StartedAt     time.Time  `gorm:"column:started_at;autoCreateTime"`
	FinishedAt    *time.Time `gorm:"column:finished_at"`
	CreateTime    time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime    time.Time  `gorm:"column:update_time;autoUpdateTime"`
}

func (CrawlRun) TableName() string { return "seo_crawl_runs" }

// CrawlPage 是抓取批次中的页面证据。
type CrawlPage struct {
	ID              int64     `gorm:"column:id;primaryKey"`
	ProjectID       string    `gorm:"column:project_id"`
	RunID           int64     `gorm:"column:run_id"`
	RequestedURL    string    `gorm:"column:requested_url"`
	FinalURL        string    `gorm:"column:final_url"`
	StatusCode      int       `gorm:"column:status_code"`
	ContentType     string    `gorm:"column:content_type"`
	Title           string    `gorm:"column:title"`
	MetaDescription string    `gorm:"column:meta_description"`
	CanonicalURL    string    `gorm:"column:canonical_url"`
	CanonicalStatus string    `gorm:"column:canonical_status"`
	MetaRobots      string    `gorm:"column:meta_robots"`
	NoIndex         bool      `gorm:"column:noindex"`
	NoFollow        bool      `gorm:"column:nofollow"`
	ResponseMS      int64     `gorm:"column:response_ms"`
	ErrorCode       string    `gorm:"column:error_code"`
	ErrorMessage    string    `gorm:"column:error_message"`
	Evidence        RawJSON   `gorm:"column:evidence;type:jsonb"`
	CreateTime      time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (CrawlPage) TableName() string { return "seo_crawl_pages" }

// CrawlLink 是抓取页面发现的链接。
type CrawlLink struct {
	ID               int64     `gorm:"column:id;primaryKey"`
	ProjectID        string    `gorm:"column:project_id"`
	RunID            int64     `gorm:"column:run_id"`
	FromPageID       int64     `gorm:"column:from_page_id"`
	FromURL          string    `gorm:"column:from_url"`
	ToURL            string    `gorm:"column:to_url"`
	Internal         bool      `gorm:"column:internal"`
	Anchor           string    `gorm:"column:anchor"`
	CreateTime       time.Time `gorm:"column:create_time;autoCreateTime"`
	FromRequestedURL string    `gorm:"-"`
}

func (CrawlLink) TableName() string { return "seo_crawl_links" }

// RuleFinding 是一条规则命中证据。
type RuleFinding struct {
	ID               int64     `gorm:"column:id;primaryKey"`
	ProjectID        string    `gorm:"column:project_id"`
	Source           string    `gorm:"column:source"`
	RunID            *int64    `gorm:"column:run_id"`
	PageID           *int64    `gorm:"column:page_id"`
	URL              string    `gorm:"column:url"`
	RuleID           string    `gorm:"column:rule_id"`
	Category         string    `gorm:"column:category"`
	Severity         string    `gorm:"column:severity"`
	Detail           string    `gorm:"column:detail"`
	Evidence         RawJSON   `gorm:"column:evidence;type:jsonb"`
	CreateTime       time.Time `gorm:"column:create_time;autoCreateTime"`
	PageRequestedURL string    `gorm:"-"`
}

func (RuleFinding) TableName() string { return "seo_rule_findings" }

// CreateCrawlRun 在工程作用域内创建一批抓取。
func (m *Model) CreateCrawlRun(ctx context.Context, projectID string, run *CrawlRun) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		run.ProjectID = projectID
		return tx.Create(run).Error
	})
}

// CreateCrawlRunIfIdle 在事务级咨询锁下检查无活跃批次后创建排队批次，避免并发 TOCTOU 竞态。
func (m *Model) CreateCrawlRunIfIdle(ctx context.Context, projectID string, run *CrawlRun) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended('seo_crawl:' || ?, 0))`, projectID).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&CrawlRun{}).
			Where("project_id = ? AND status IN ?", projectID, []string{"queued", "running"}).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return seoenums.Err(seoenums.ErrCrawlRunning)
		}
		run.ProjectID = projectID
		return tx.Create(run).Error
	})
}

// SetCrawlRunStatus 仅在批次仍为 queued/running 时更新状态与错误，避免覆盖已取消/已结束终态。
func (m *Model) SetCrawlRunStatus(ctx context.Context, projectID string, runID int64, status, errText string) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&CrawlRun{}).
			Where("project_id = ? AND id = ? AND status IN ?", projectID, runID, []string{"queued", "running"}).
			Updates(map[string]any{"status": status, "error": errText, "update_time": time.Now()})
		affected = res.RowsAffected
		return res.Error
	})
	return affected > 0, err
}

// SaveCrawlResult 在一个工程事务里覆盖批次结果并写终态；若批次已被取消或结束则跳过覆盖。
func (m *Model) SaveCrawlResult(ctx context.Context, projectID string, run *CrawlRun,
	pages []CrawlPage, links []CrawlLink, findings []RuleFinding) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var current CrawlRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "status").
			Where("project_id = ? AND id = ?", projectID, run.ID).
			First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if current.Status != "queued" && current.Status != "running" {
			return nil
		}
		if err := tx.Where("project_id = ? AND run_id = ?", projectID, run.ID).Delete(&RuleFinding{}).Error; err != nil {
			return err
		}
		if err := tx.Where("project_id = ? AND run_id = ?", projectID, run.ID).Delete(&CrawlLink{}).Error; err != nil {
			return err
		}
		if err := tx.Where("project_id = ? AND run_id = ?", projectID, run.ID).Delete(&CrawlPage{}).Error; err != nil {
			return err
		}
		for i := range pages {
			pages[i].ProjectID = projectID
			pages[i].RunID = run.ID
			if len(pages[i].Evidence) == 0 {
				pages[i].Evidence = RawJSON(`{}`)
			}
		}
		if len(pages) > 0 {
			if err := tx.CreateInBatches(pages, 100).Error; err != nil {
				return err
			}
		}
		pageIDs := make(map[string]int64, len(pages))
		for i := range pages {
			pageIDs[pages[i].RequestedURL] = pages[i].ID
		}
		validLinks := make([]CrawlLink, 0, len(links))
		for i := range links {
			pageID := pageIDs[links[i].FromRequestedURL]
			if pageID == 0 {
				continue
			}
			links[i].ProjectID = projectID
			links[i].RunID = run.ID
			links[i].FromPageID = pageID
			links[i].FromURL = links[i].FromRequestedURL
			validLinks = append(validLinks, links[i])
		}
		if len(validLinks) > 0 {
			if err := tx.CreateInBatches(validLinks, 500).Error; err != nil {
				return err
			}
		}
		runID := run.ID
		for i := range findings {
			findings[i].ProjectID = projectID
			findings[i].Source = "crawl"
			findings[i].RunID = &runID
			if len(findings[i].Evidence) == 0 {
				findings[i].Evidence = RawJSON(`{}`)
			}
			if pageID := pageIDs[findings[i].PageRequestedURL]; pageID > 0 {
				findings[i].PageID = &pageID
			}
		}
		if len(findings) > 0 {
			if err := tx.CreateInBatches(findings, 500).Error; err != nil {
				return err
			}
		}
		run.ProjectID = projectID
		run.PagesFetched = len(pages)
		run.FindingsCount = len(findings)
		if len(run.Evidence) == 0 {
			run.Evidence = RawJSON(`{}`)
		}
		return tx.Model(&CrawlRun{}).Where("project_id = ? AND id = ?", projectID, run.ID).
			Updates(map[string]any{
				"status": run.Status, "error": run.Error, "evidence": run.Evidence,
				"pages_fetched": run.PagesFetched, "findings_count": run.FindingsCount,
				"finished_at": run.FinishedAt, "update_time": time.Now(),
			}).Error
	})
}

// CrawlRunByID 在工程作用域内读取一个抓取批次。
func (m *Model) CrawlRunByID(ctx context.Context, projectID string, runID int64) (*CrawlRun, error) {
	var row CrawlRun
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, runID).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// LatestCrawlRun 读取本工程最近一次抓取。
func (m *Model) LatestCrawlRun(ctx context.Context, projectID string) (*CrawlRun, error) {
	var row CrawlRun
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("started_at DESC, id DESC").First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListCrawlRuns 读取最近的抓取批次。
func (m *Model) ListCrawlRuns(ctx context.Context, projectID string, limit int) ([]CrawlRun, error) {
	var rows []CrawlRun
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("started_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// CrawlEvidence 在同一工程作用域读取选中批次的规则与页面，按抓取顺序返回页面。
func (m *Model) CrawlEvidence(ctx context.Context, projectID string, runID int64, findingLimit, pageLimit int) ([]RuleFinding, []CrawlPage, error) {
	var findings []RuleFinding
	var pages []CrawlPage
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ? AND source = ? AND run_id = ?", projectID, "crawl", runID).
			Order("CASE severity WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END, id ASC").
			Limit(findingLimit).Find(&findings).Error; err != nil {
			return err
		}
		return tx.Select("final_url", "status_code", "response_ms", "error_code", "evidence").
			Where("project_id = ? AND run_id = ?", projectID, runID).
			Order("id ASC").Limit(pageLimit).Find(&pages).Error
	})
	return findings, pages, err
}

// CancelCrawlRun 把仍在运行的批次标记为取消；已终止的批次不再改写。
func (m *Model) CancelCrawlRun(ctx context.Context, projectID string, runID int64) (bool, error) {
	var affected int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		result := tx.Model(&CrawlRun{}).
			Where("project_id = ? AND id = ? AND status IN ?", projectID, runID, []string{"queued", "running"}).
			Updates(map[string]any{
				"status": "cancelled", "finished_at": time.Now(), "update_time": time.Now(),
			})
		affected = result.RowsAffected
		return result.Error
	})
	return affected > 0, err
}

// FailStaleCrawlRuns 把超时未推进的批次标记失败，避免重启后永远“运行中”。
func (m *Model) FailStaleCrawlRuns(ctx context.Context, projectID string, before time.Time) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&CrawlRun{}).
			Where("project_id = ? AND status IN ? AND started_at < ?", projectID,
				[]string{"queued", "running"}, before).
			Updates(map[string]any{
				"status": "failed", "error": "interrupted", "finished_at": time.Now(), "update_time": time.Now(),
			}).Error
	})
}

// HasActiveCrawlRun 判断本工程是否已有排队或运行中的抓取。
func (m *Model) HasActiveCrawlRun(ctx context.Context, projectID string) (bool, error) {
	var count int64
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&CrawlRun{}).
			Where("project_id = ? AND status IN ?", projectID, []string{"queued", "running"}).
			Count(&count).Error
	})
	return count > 0, err
}
