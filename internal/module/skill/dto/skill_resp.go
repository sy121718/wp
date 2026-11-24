package skilldto

// ProjectOption 是工程选择项。
type ProjectOption struct {
	ID   string
	Name string
}

// SkillRow 是技能目录的一行。
type SkillRow struct {
	Key         string
	Name        string
	Description string
	Version     string
	Enabled     bool
}

// SkillRunRow 是最近运行的一行。
type SkillRunRow struct {
	ID        string
	SkillKey  string
	Status    string
	StartedAt string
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
	RunID  string
	Skill  string
	Status string
	Hits   []SkillHitRow
}
