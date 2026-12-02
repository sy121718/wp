package seohttp

import "go_wp/pkg/modulekit"

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
// 共享表（page_routes / setting_audit_logs 等）不在此声明。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name: "seo",
		Tables: []string{
			"seo_approvals",
			"seo_budget_reservations",
			"seo_budgets",
			"seo_collections",
			"seo_crawl_links",
			"seo_crawl_pages",
			"seo_crawl_runs",
			"seo_daily_metrics",
			"seo_ga4_rows",
			"seo_gsc_rows",
			"seo_index_snapshots",
			"seo_index_urls",
			"seo_job_events",
			"seo_job_nodes",
			"seo_jobs",
			"seo_project_bindings",
			"seo_provider_connections",
			"seo_raw_artifacts",
			"seo_report_runs",
			"seo_research_artifacts",
			"seo_research_tasks",
			"seo_review_verdicts",
			"seo_rule_findings",
			"seo_sitemap_syncs",
			"seo_sitemap_urls",
			"seo_task_approvals",
			"seo_tasks",
			"seo_tool_calls",
		},
		I18nShards: []string{"seo"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *SeoModule) ModuleManifest() modulekit.Manifest { return Manifest() }
