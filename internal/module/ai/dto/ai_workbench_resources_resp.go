package aidto

type WorkbenchFileImportResp struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

type ReplicaComparison struct {
	OriginalPreview string  `json:"originalPreview"`
	DraftPreview    string  `json:"draftPreview"`
	ChangedPct      float64 `json:"changedPct"`
	MeanError       float64 `json:"meanError"`
	InitialError    float64 `json:"initialError"`
}

type WorkbenchReplicaResp struct {
	TaskID        string                `json:"taskId"`
	Summary       string                `json:"summary"`
	Sections      int                   `json:"sections"`
	Limitations   []string              `json:"limitations"`
	Corrections   []string              `json:"corrections"`
	Desktop       ReplicaComparison     `json:"desktop"`
	Mobile        ReplicaComparison     `json:"mobile"`
	ActionConfirm ActionConfirmCardResp `json:"actionConfirm"`
}
