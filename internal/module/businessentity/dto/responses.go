package businessentitydto

type SubjectResp struct {
	ID, Code, Name, Status string
	AuthRevision           int64
}
type MemberResp struct {
	AdminID uint64
	Status  string
}
type SiteGrantResp struct {
	AdminID uint64
	SiteRef
	Capability Capability
	Status     string
}
type GovernanceDetail struct {
	Subject SubjectResp
	Members []MemberResp
	Sites   []SiteGrantResp
}
type SubjectPage struct {
	Items   []SubjectResp
	Next    string
	HasMore bool
}
