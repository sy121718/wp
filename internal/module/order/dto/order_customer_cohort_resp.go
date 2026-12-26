package orderdto

type CustomerCohortCell struct {
	MonthIndex int `json:"monthIndex"`

	Month string `json:"month"`

	ActiveCustomers int64 `json:"activeCustomers"`

	RetentionRatePct float64 `json:"retentionRatePct"`

	Reached bool `json:"reached"`
}

type CustomerCohortRow struct {
	CohortMonth string `json:"cohortMonth"`

	CohortSize int64 `json:"cohortSize"`

	Cells []CustomerCohortCell `json:"cells"`
}

type CustomerCohortResp struct {
	ProjectID string `json:"projectId"`
	From      string `json:"from"`
	To        string `json:"to"`

	Months       int   `json:"months"`
	MonthIndices []int `json:"monthIndices"`

	Cohorts int64 `json:"cohorts"`

	Customers int64 `json:"customers"`

	Rows []CustomerCohortRow `json:"rows"`
}
