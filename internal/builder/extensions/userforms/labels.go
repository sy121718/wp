package userforms

type userCommonLabels struct {
	SessionNotReady string
	GoLogin         string
}

func userCommonLabelsOf(text func(string, string) string) userCommonLabels {
	return userCommonLabels{
		SessionNotReady: text("site.fragment.common.session_not_ready", "会话未就绪，请刷新页面后重试。"),
		GoLogin:         text("site.fragment.common.go_login", "去登录"),
	}
}

type userLoginLabels struct {
	userCommonLabels
	Identity  string
	Password  string
	Remember  string
	Submit    string
	NoAccount string
	Register  string
	Forgot    string
}

func userLoginLabelsOf(text func(string, string) string) userLoginLabels {
	return userLoginLabels{
		userCommonLabels: userCommonLabelsOf(text),
		Identity:         text("ulgidentity", "邮箱或用户名"),
		Password:         text("ulgpassword", "密码"),
		Remember:         text("ulgremember", "记住我（7 天）"),
		Submit:           text("ulgsubmit", "登录"),
		NoAccount:        text("ulgnoaccount", "还没有账号？"),
		Register:         text("ulgregister", "去注册"),
		Forgot:           text("ulgforgot", "忘记密码？"),
	}
}

type userRegisterLabels struct {
	userCommonLabels
	Username     string
	Email        string
	Nickname     string
	Password     string
	Submit       string
	AfterNote    string
	HasAccount   string
	Login        string
	VerifyCode   string
	VerifySubmit string
	VerifyNote   string
	Resend       string
	HaveCode     string
	BackRegister string
	MailFailed   string
	Activated    string
}

func userRegisterLabelsOf(text func(string, string) string) userRegisterLabels {
	return userRegisterLabels{
		userCommonLabels: userCommonLabelsOf(text),
		Username:         text("urgusername", "用户名"),
		Email:            text("urgemail", "邮箱"),
		Nickname:         text("urgnickname", "昵称（可选）"),
		Password:         text("urgpassword", "密码"),
		Submit:           text("urgsubmit", "注册"),
		AfterNote:        text("urgafternote", "注册后在这里输入邮箱验证码，完成账号激活。"),
		HasAccount:       text("urghasaccount", "已经有账号？"),
		Login:            text("urglogin", "去登录"),
		VerifyCode:       text("urgverifycode", "邮箱验证码"),
		VerifySubmit:     text("urgverifysubmit", "完成激活"),
		VerifyNote:       text("urgverifynote", "请输入邮箱收到的 8 位验证码。"),
		Resend:           text("urgresend", "重新发送验证码"),
		HaveCode:         text("urghavecode", "已有验证码？"),
		BackRegister:     text("urgback", "返回注册"),
		MailFailed:       text("urgmailfail", "账号已创建，验证邮件暂未发送，请重试发送验证码。"),
		Activated:        text("urgactivated", "邮箱验证成功，请登录。"),
	}
}

type userForgotLabels struct {
	userCommonLabels
	Email     string
	Submit    string
	Privacy   string
	BackLogin string
	Sent      string
}

func userForgotLabelsOf(text func(string, string) string) userForgotLabels {
	return userForgotLabels{
		userCommonLabels: userCommonLabelsOf(text),
		Email:            text("ufgemail", "注册邮箱"),
		Submit:           text("ufgsubmit", "发送重置验证码"),
		Privacy:          text("ufgprivacy", "如果该邮箱已注册，你将收到一封包含重置验证码的邮件。"),
		BackLogin:        text("ufgbacklogin", "返回登录"),
		Sent:             text("ufgsent", "若邮箱已注册，请查收 8 位验证码并设置新密码。"),
	}
}

type userResetLabels struct {
	userCommonLabels
	Email      string
	Code       string
	Password   string
	Submit     string
	RevokeNote string
}

func userResetLabelsOf(text func(string, string) string) userResetLabels {
	return userResetLabels{
		userCommonLabels: userCommonLabelsOf(text),
		Email:            text("ursemail", "邮箱"),
		Code:             text("urscode", "邮箱验证码"),
		Password:         text("urspassword", "新密码"),
		Submit:           text("urssubmit", "设置新密码"),
		RevokeNote:       text("ursrevokenote", "改完密码会撤销该账号的全部登录会话（包括其它设备）。"),
	}
}

type userAccountPanelLabels struct {
	userCommonLabels
	LoggedIn      string
	AccountCenter string
	AccountHint   string
	Logout        string
	Guest         string
	NoAccount     string
	Register      string
}

func userAccountPanelLabelsOf(text func(string, string) string) userAccountPanelLabels {
	return userAccountPanelLabels{
		userCommonLabels: userCommonLabelsOf(text),
		LoggedIn:         text("uplloggedin", "你已登录。"),
		AccountCenter:    text("uplacctcenter", "进入账号中心"),
		AccountHint:      text("uplaccthint", "（资料 / 偏好 / 改密码 / 登录设备）"),
		Logout:           text("upllogout", "退出登录"),
		Guest:            text("uplguest", "你还没有登录。"),
		NoAccount:        text("uplnoaccount", "没有账号？"),
		Register:         text("uplregister", "注册一个"),
	}
}

type userAccountProfileLabels struct {
	userCommonLabels
	NeedLogin    string
	Unavailable  string
	Username     string
	Email        string
	Verified     string
	Unverified   string
	RegisteredAt string
	LastLogin    string
	Nickname     string
	Gender       string
	GenderUnset  string
	GenderMale   string
	GenderFemale string
	FirstName    string
	LastName     string
	Birthday     string
	Phone        string
	Website      string
	Company      string
	Country      string
	Province     string
	City         string
	Zip          string
	Address      string
	Bio          string
	Save         string
}

func userAccountProfileLabelsOf(text func(string, string) string) userAccountProfileLabels {
	return userAccountProfileLabels{
		userCommonLabels: userCommonLabelsOf(text),
		NeedLogin:        text("uacneedprofile", "请先登录后再查看账号资料。"),
		Unavailable:      text("uacunavail", "账号资料暂不可用，请稍后再试。"),
		Username:         text("uacusername", "用户名"),
		Email:            text("uacemail", "邮箱"),
		Verified:         text("uacverified", "已验证"),
		Unverified:       text("uacunverified", "未验证"),
		RegisteredAt:     text("uacregat", "注册时间"),
		LastLogin:        text("uaclastlogin", "上次登录"),
		Nickname:         text("uacnickname", "昵称"),
		Gender:           text("uacgender", "性别"),
		GenderUnset:      text("uacgender_unset", "未填写"),
		GenderMale:       text("uacgender_male", "男"),
		GenderFemale:     text("uacgender_female", "女"),
		FirstName:        text("uacfirstname", "名"),
		LastName:         text("uaclastname", "姓"),
		Birthday:         text("uacbirthday", "生日"),
		Phone:            text("uacphone", "电话"),
		Website:          text("uacwebsite", "个人主页"),
		Company:          text("uaccompany", "公司 / 组织"),
		Country:          text("uaccountry", "国家 / 地区"),
		Province:         text("uacprovince", "省 / 州"),
		City:             text("uaccity", "城市"),
		Zip:              text("uaczip", "邮编"),
		Address:          text("uacaddress", "地址"),
		Bio:              text("uacbio", "简介"),
		Save:             text("uacsaveprofile", "保存资料"),
	}
}

type userAccountPreferenceLabels struct {
	userCommonLabels
	NeedLogin         string
	Unavailable       string
	PageSize          string
	Visibility        string
	VisibilityPublic  string
	VisibilityMembers string
	VisibilityPrivate string
	Timezone          string
	EmailNotify       string
	SmsNotify         string
	ShowOnline        string
	Save              string
}

func userAccountPreferenceLabelsOf(text func(string, string) string) userAccountPreferenceLabels {
	return userAccountPreferenceLabels{
		userCommonLabels:  userCommonLabelsOf(text),
		NeedLogin:         text("uacneedpref", "请先登录后再查看账号偏好。"),
		Unavailable:       text("uacunavail_preference", "账号偏好暂不可用，请稍后再试。"),
		PageSize:          text("uacpagesize", "每页条数"),
		Visibility:        text("uacvisibility", "主页可见性"),
		VisibilityPublic:  text("uacvisibility_public", "所有人可见"),
		VisibilityMembers: text("uacvisibility_members", "仅登录用户"),
		VisibilityPrivate: text("uacvisibility_private", "仅自己"),
		Timezone:          text("uactimezone", "时区"),
		EmailNotify:       text("uacemail_notify", "接收邮件通知"),
		SmsNotify:         text("uacsmsnotify", "接收短信通知"),
		ShowOnline:        text("uacshowonline", "公开我的在线状态"),
		Save:              text("uacsavepref", "保存偏好"),
	}
}

type userAccountPasswordLabels struct {
	userCommonLabels
	NeedLogin   string
	Current     string
	NewPassword string
	Hint        string
	Submit      string
}

func userAccountPasswordLabelsOf(text func(string, string) string) userAccountPasswordLabels {
	return userAccountPasswordLabels{
		userCommonLabels: userCommonLabelsOf(text),
		NeedLogin:        text("uacneedpass", "请先登录后再修改密码。"),
		Current:          text("uaccurpass", "当前密码"),
		NewPassword:      text("uacnewpass", "新密码"),
		Hint:             text("uacpasshint", "至少 8 位。修改成功后所有设备都会退出登录。"),
		Submit:           text("uacchgpass", "修改密码"),
	}
}

type userAccountSessionsLabels struct {
	userCommonLabels
	Unavailable    string
	NeedLogin      string
	Empty          string
	UnknownBrowser string
	CurrentDevice  string
	IPUnknown      string
	LastActive     string
	LoggedInAt     string
	Revoke         string
	RevokeOthers   string
}

func userAccountSessionsLabelsOf(text func(string, string) string) userAccountSessionsLabels {
	return userAccountSessionsLabels{
		userCommonLabels: userCommonLabelsOf(text),
		Unavailable:      text("uacsessunavail", "登录设备暂不可用，请稍后再试。"),
		NeedLogin:        text("uacneedsess", "请先登录后再查看登录设备。"),
		Empty:            text("uacsessempty", "没有其它登录设备。"),
		UnknownBrowser:   text("uacunknownbr", "未知浏览器"),
		CurrentDevice:    text("uaccurdevice", "当前设备"),
		IPUnknown:        text("uacipunknown", "IP 未知"),
		LastActive:       text("uaclastactive", "最近活跃"),
		LoggedInAt:       text("uacloggedinat", "登录于"),
		Revoke:           text("uacrevoke", "踢出"),
		RevokeOthers:     text("uacrevoke_others", "退出其它所有设备"),
	}
}

type Labels struct {
	Login      userLoginLabels
	Register   userRegisterLabels
	Forgot     userForgotLabels
	Reset      userResetLabels
	Account    userAccountPanelLabels
	Profile    userAccountProfileLabels
	Preference userAccountPreferenceLabels
	Password   userAccountPasswordLabels
	Sessions   userAccountSessionsLabels
}

func labelsOf(text func(string, string) string) Labels {
	return Labels{Login: userLoginLabelsOf(text), Register: userRegisterLabelsOf(text), Forgot: userForgotLabelsOf(text), Reset: userResetLabelsOf(text), Account: userAccountPanelLabelsOf(text), Profile: userAccountProfileLabelsOf(text), Preference: userAccountPreferenceLabelsOf(text), Password: userAccountPasswordLabelsOf(text), Sessions: userAccountSessionsLabelsOf(text)}
}
