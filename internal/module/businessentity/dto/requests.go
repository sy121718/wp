package businessentitydto

type CreateSubjectReq struct {
	Code   string `form:"code"`
	Name   string `form:"name"`
	Reason string `form:"reason"`
}
type RevisionReq struct {
	SubjectID            string `form:"subjectId"`
	ExpectedAuthRevision int64  `form:"expectedAuthRevision"`
	Reason               string `form:"reason"`
}
type BindProjectReq struct {
	RevisionReq
	ProjectID string `form:"projectId"`
}
type MemberReq struct {
	RevisionReq
	AdminID uint64 `form:"adminId"`
	Enabled bool   `form:"enabled"`
}
type SiteGrantReq struct {
	RevisionReq
	AdminID uint64 `form:"adminId"`
	SiteRef
	Capability Capability `form:"capability"`
	Enabled    bool       `form:"enabled"`
}
type SubjectStatusReq struct {
	RevisionReq
	Enabled bool `form:"enabled"`
}
type SubjectQuery struct {
	After string `form:"after"`
	Limit int    `form:"limit"`
}
