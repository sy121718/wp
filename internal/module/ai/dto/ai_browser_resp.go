package aidto

type BrowserJobResp struct {
	Token  string `json:"token,omitempty"`
	Action string `json:"action,omitempty"`
	HTML   string `json:"html,omitempty"`
	Width  int    `json:"width,omitzero"`
	Height int    `json:"height,omitzero"`
	Limit  int    `json:"limit,omitzero"`
	Ref    string `json:"ref,omitempty"`
	Delta  int    `json:"delta,omitzero"`
}
type BrowserAcceptedResp struct {
	Accepted bool `json:"accepted"`
}
