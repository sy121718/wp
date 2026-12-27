package reference

// CaptureResult 是隔离浏览器的观察结果。图片和快照只在内存内重放，不随 JSON 发送。
type CaptureResult struct {
	URL         string                `json:"url"`
	Mode        string                `json:"mode"`
	Title       string                `json:"title"`
	Description string                `json:"description"`
	Sections    []Section             `json:"sections"`
	Images      map[string]ImageAsset `json:"-"`
	Desktop     Viewport              `json:"desktop"`
	Mobile      Viewport              `json:"mobile"`
	Warnings    []string              `json:"warnings,omitempty"`
}

type ImageAsset struct {
	Data   []byte `json:"-"`
	MIME   string `json:"mime"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ImageEffect 仅关联同区块的图片编号。Inferred 表示只有同卡片的后代图片规则，背景缩放为推断。
type ImageEffect struct {
	Tint     string  `json:"tint,omitempty"`
	Index    int     `json:"index"`
	Hover    bool    `json:"hover,omitempty"`
	Focus    bool    `json:"focus,omitempty"`
	Zoom     float64 `json:"zoom,omitempty"`
	Glow     bool    `json:"glow,omitempty"`
	Inferred bool    `json:"inferred,omitempty"`
}

type ScrollTrack struct {
	Colors []string      `json:"colors,omitempty"`
	Angle  int           `json:"angle,omitempty"`
	Text   string        `json:"text,omitempty"`
	Role   string        `json:"role"`
	Frames []MotionFrame `json:"frames"`
}

// MotionFrame 只接收有界数字，不把外站的 CSS、动画名、选择器传给构建器。
type MotionFrame struct {
	Offset     float64  `json:"offset"`
	Opacity    *float64 `json:"opacity,omitempty"`
	Scale      *float64 `json:"scale,omitempty"`
	Y          *float64 `json:"y,omitempty"`
	Blur       *float64 `json:"blur,omitempty"`
	Brightness *float64 `json:"brightness,omitempty"`
}

type Section struct {
	ImageEffects []ImageEffect `json:"imageEffects,omitempty"`
	Tracks       []ScrollTrack `json:"tracks,omitempty"`
	Slides       []Slide       `json:"slides,omitempty"`
	MobileSlides []Slide       `json:"mobileSlides,omitempty"`
	Order        int           `json:"order"`
	Kind         string        `json:"kind"`
	Title        string        `json:"title"`
	Text         string        `json:"text"`
	Headings     []string      `json:"headings,omitempty"`
	Paragraphs   []string      `json:"paragraphs,omitempty"`
	Images       []string      `json:"images,omitempty"`
	MobileImages []string      `json:"mobileImages,omitempty"`
	Actions      []Action      `json:"actions,omitempty"`
	FAQ          []FAQ         `json:"faq,omitempty"`
	Desktop      Layout        `json:"desktop"`
	Mobile       Layout        `json:"mobile"`
}

type Action struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type FAQ struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type Layout struct {
	HeadingX     int    `json:"headingX"`
	HeadingY     int    `json:"headingY"`
	ImageX       int    `json:"imageX"`
	ImageY       int    `json:"imageY"`
	ImageWidth   int    `json:"imageWidth"`
	ImageHeight  int    `json:"imageHeight"`
	BodyFontSize int    `json:"bodyFontSize"`
	BodyColor    string `json:"bodyColor"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	ContentWidth int    `json:"contentWidth"`
	FontSize     int    `json:"fontSize"`
	Columns      int    `json:"columns"`
	Color        string `json:"color"`
	Background   string `json:"background"`
	FontFamily   string `json:"fontFamily"`
}

type Viewport struct {
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	CapturedHeight int    `json:"capturedHeight"`
	PNG            []byte `json:"-"`
}

type Comparison struct {
	Sections []Section  `json:"sections"`
	Desktop  Difference `json:"desktop"`
	Mobile   Difference `json:"mobile"`
}

type Difference struct {
	Candidate  Viewport `json:"candidate"`
	ChangedPct float64  `json:"changedPct"`
	MeanError  float64  `json:"meanError"`
	DiffPNG    []byte   `json:"-"`
}

type Slide struct {
	Image string `json:"image"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}
