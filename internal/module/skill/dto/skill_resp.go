package skilldto

import "time"

// ProjectOption 是工程选择项。
type ProjectOption = struct{ ID, Name string }

// SkillRow 是技能目录的一行。
type SkillRow struct {
	Key                                           string
	Name                                          string
	Description                                   string
	Version                                       string
	Enabled                                       bool
	NextEnabled                                   bool
	Repository, Entry, Revision, Hash, Generation string
	Offline                                       bool
	History                                       []RepositoryHistory
}

// SkillRunRow 是最近运行的一行。
type SkillRunRow struct {
	ID        string
	SkillKey  string
	Status    string
	StartedAt time.Time
	Error     string
}

// SkillPageResp 是 Skills 页数据。
type SkillPageResp struct {
	Projects []ProjectOption
	Selected string
	Skills   []SkillRow
	Runs     []SkillRunRow
}

// SkillHitRow 是知识检索技能的一条引用。
type SkillHitRow struct {
	Scope       string `json:"scope"`
	Title       string
	DocKey      string
	VersionNo   int
	ChunkNo     int
	StartOffset int
	EndOffset   int
	Snippet     string
}

// SkillRunResp 是一次技能运行的展示结果。
type SkillRunResp struct {
	RunID  string        `json:"runId"`
	Skill  string        `json:"skill"`
	Status string        `json:"status"`
	Hits   []SkillHitRow `json:"hits"`
	Report *SkillReport  `json:"report,omitempty"`
}

// SkillReport 是本轮分析结果。Findings 的证据只来自本次输入，不能当作实时核验。
type SkillReport struct {
	Kind        string         `json:"kind"`
	Summary     string         `json:"summary"`
	Findings    []SkillFinding `json:"findings"`
	Outline     []string       `json:"outline,omitempty"`
	Draft       string         `json:"draft,omitempty"`
	Limitations []string       `json:"limitations,omitempty"`
}

type SkillFinding struct {
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Action   string   `json:"action,omitempty"`
	URL      string   `json:"url,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
	Line     int      `json:"line,omitempty"`
}

type RepositoryPreview struct {
	Project, Skill, Version, Repository, Entry, Revision, Hash, Name, Description string
	Offline                                                                       bool
	Files, Records, Omitted                                                       int
	Unsupported                                                                   []string
	Samples                                                                       []SkillFinding
}

type RepositoryHistory struct {
	Version, Revision, Hash string
	Offline                 bool
}
