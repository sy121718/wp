package video

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func validateRaw(t *testing.T, raw string) error {
	t.Helper()
	c := &Component{}
	return c.Validate(&core.Node{ID: "vid", Type: Type, Props: json.RawMessage(raw)}, map[string]bool{})
}

func TestVideoValidateRejectsDangerousSchemes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"javascript 协议", `{"url":"javascript:alert(1)"}`, "媒体字段"},
		{"data 协议", `{"url":"data:video/mp4;base64,AAAA"}`, "媒体字段"},
		{"未授权站内路径", `{"url":"/unowned/clip.mp4"}`, "媒体字段"},
		{"封面图 javascript", `{"url":"https://example.com/clip.mp4","poster":"javascript:alert(1)"}`, "媒体字段"},
		{"字幕 data 协议", `{"url":"https://example.com/clip.mp4","captionsSrc":"data:text/vtt,WEBVTT"}`, "媒体字段"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateRaw(t, c.raw)
			if err == nil {
				t.Fatalf("%s 应被拒绝", c.raw)
			}
			if !strings.Contains(err.Error(), "vid") || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("错误应同时定位节点与原因（含 %q）: %v", c.want, err)
			}
		})
	}
}

func TestVideoValidateAcceptsPlayableTargets(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"站内 mp4", `{"url":"/storage/videos/demo.mp4"}`},
		{"带查询串的 mp4", `{"url":"https://example.com/clip.mp4?token=1"}`},
		{"webm", `{"url":"https://example.com/clip.webm"}`},
		{"youtube watch", `{"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ"}`},
		{"youtube shorts", `{"url":"https://www.youtube.com/shorts/abc12345xyz"}`},
		{"youtu.be", `{"url":"https://youtu.be/dQw4w9WgXcQ?t=30"}`},
		{"youtube live", `{"url":"https://www.youtube.com/live/abc12345xyz"}`},
		{"vimeo 数字路径", `{"url":"https://vimeo.com/76979871"}`},
		{"vimeo channels", `{"url":"https://vimeo.com/channels/staffpicks/76979871"}`},
		{"vimeo groups", `{"url":"https://vimeo.com/groups/motion/videos/76979871"}`},
		{"vimeo album", `{"url":"https://vimeo.com/album/123/video/76979871"}`},
		{"player 透传", `{"url":"https://player.vimeo.com/showcase/1234567"}`},
		{"封面与字幕", `{"url":"/storage/videos/demo.mp4","poster":"/storage/poster.jpg","captionsSrc":"https://example.com/c.vtt"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := validateRaw(t, c.raw); err != nil {
				t.Fatalf("%s 应通过校验: %v", c.raw, err)
			}
		})
	}
}

func TestVideoValidateExplainsNonMediaLinks(t *testing.T) {
	err := validateRaw(t, `{"url":"https://example.com/page.html"}`)
	if err == nil {
		t.Fatal("非媒体扩展名的 http(s) 链接应被拒绝")
	}
	if !strings.Contains(err.Error(), "vid") || !strings.Contains(err.Error(), "不是可播放的视频文件") {
		t.Fatalf("错误应可行动并定位节点: %v", err)
	}

	err = validateRaw(t, `{"url":"https://vimeo.com/showcase/123"}`)
	if err == nil {
		t.Fatal("无法归一的 vimeo 页面应被拒绝")
	}
	if !strings.Contains(err.Error(), "Vimeo") || !strings.Contains(err.Error(), "单个视频") {
		t.Fatalf("平台链接错误应说明需要单视频页: %v", err)
	}

	if err := validateRaw(t, `{"url":"https://www.youtube.com/playlist?list=PL123"}`); err != nil {
		t.Fatalf("https playlist 仍走白名单透传: %v", err)
	}
}

// 历史文档缺 controls 字段时构建侧必须开控件；显式 false 才关闭。
func TestVideoControlsDefaultOn(t *testing.T) {
	if !BuildView(&Props{}).Controls {
		t.Fatal("缺 controls 字段时应输出播放控件")
	}
	off := false
	if BuildView(&Props{Controls: &off}).Controls {
		t.Fatal("显式 false 应关闭播放控件")
	}
	on := true
	if !BuildView(&Props{Controls: &on}).Controls {
		t.Fatal("显式 true 应开启播放控件")
	}
	if p := (*Props)(nil); !p.ControlsOrDefault() {
		t.Fatal("nil props 也应按缺省开启")
	}
}
