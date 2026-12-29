package userdto

import (
	"go_wp/pkg/utils"
)

type RegisterReq struct {
	ChallengeToken string `form:"challenge_token" json:"challenge_token,omitempty" binding:"omitempty,max=2048"`
	Host           string `form:"-" json:"-"`
	Username       string `form:"username" json:"username"`
	Email          string `form:"email" json:"email"`
	Password       string `form:"password" json:"password"`
	Nickname       string `form:"nickname" json:"nickname"`

	ProjectID        string `form:"-" json:"-"`
	SiteID           string `form:"-" json:"-"`
	GuestKey         string `form:"-" json:"-"`
	RegisterIP       string `form:"-" json:"-"`
	RegisterLocation string `form:"-" json:"-"`

	Locale string `form:"-" json:"-"`
}

type ActivateEmailReq struct {
	Key string `form:"key" json:"key"`

	Locale string `form:"-" json:"-"`
}

type ResendActivationReq struct {
	Email  string `form:"email" json:"email"`
	Locale string `form:"-" json:"-"`
}

type PasswordResetReqRequest struct {
	Email  string `form:"email" json:"email"`
	Locale string `form:"-" json:"-"`
}

type ResetPasswordReq struct {
	Email       string `form:"email" json:"email"`
	Key         string `form:"key" json:"key"`
	NewPassword string `form:"password" json:"password"`
}

type LoginReq struct {
	ChallengeToken string `form:"challenge_token" json:"challenge_token,omitempty" binding:"omitempty,max=2048"`
	Account        string `form:"account" json:"account"`
	Password       string `form:"password" json:"password"`

	RememberMe bool `form:"remember,checkbox" json:"remember"`
}

type LoginResp struct {
	Token     string
	UserID    uint64
	Username  string
	Nickname  string
	Avatar    string
	Email     string
	ExpiresAt utils.JSONTime
}

type SessionItem struct {
	ID           string
	UserAgent    string
	IP           string
	Location     string
	LastActiveAt *utils.JSONTime
	CreatedAt    *utils.JSONTime

	LastActiveText string
	CreatedText    string

	Current bool
}

type UpdateProfileReq struct {
	UserID    uint64 `form:"-" json:"-"`
	Nickname  string `form:"nickname" json:"nickname"`
	FirstName string `form:"firstName" json:"firstName"`
	LastName  string `form:"lastName" json:"lastName"`

	Gender   int    `form:"gender,default=0" json:"gender"`
	Birthday string `form:"birthday" json:"birthday"`
	Bio      string `form:"bio" json:"bio"`
	Website  string `form:"website" json:"website"`
	Locale   string `form:"locale" json:"locale"`
	Timezone string `form:"timezone" json:"timezone"`
	Country  string `form:"country" json:"country"`
	Province string `form:"province" json:"province"`
	City     string `form:"city" json:"city"`
	Address  string `form:"address" json:"address"`
	Postcode string `form:"postcode" json:"postcode"`
	Phone    string `form:"phone" json:"phone"`
	Company  string `form:"company" json:"company"`
}

type UpdatePreferenceReq struct {
	UserID            uint64 `form:"-" json:"-"`
	Theme             string `form:"theme" json:"theme"`
	Locale            string `form:"locale" json:"locale"`
	Timezone          string `form:"timezone" json:"timezone"`
	PageSize          int    `form:"pageSize,default=20" json:"pageSize"`
	EmailNotify       bool   `form:"emailNotify,checkbox" json:"emailNotify"`
	SmsNotify         bool   `form:"smsNotify,checkbox" json:"smsNotify"`
	ProfileVisibility string `form:"profileVisibility" json:"profileVisibility"`
	ShowOnline        bool   `form:"showOnline,checkbox" json:"showOnline"`
}

type ChangePasswordReq struct {
	UserID      uint64 `form:"-" json:"-"`
	OldPassword string `form:"oldPassword" json:"oldPassword"`
	NewPassword string `form:"newPassword" json:"newPassword"`
}

type SiteRevokeReq struct {
	ID string `form:"id" json:"id"`
}
