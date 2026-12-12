package producthotspot

import (
	"testing"
)

func TestBuildViewCoordinatesAndFlip(t *testing.T) {
	v := BuildView(&Props{
		SceneImage: "/scene.jpg",
		Currency:   "¥",
		OpenFirst:  true,
		Spots: []HotspotItem{
			{Title: "耳机", X: 2, Y: 50, Price: "999", URL: "javascript:alert(1)"},
			{Title: "台灯", X: 80, Y: 75, Price: "299", URL: "/p/lamp"},
			{Title: "键盘", X: 45, Y: 40, Price: "499", URL: "/p/kbd"},
		},
	})
	if v.Empty || len(v.Spots) != 3 {
		t.Fatalf("热区列表构建失败: %+v", v)
	}
	if v.Spots[0].X != "5.0" || !v.Spots[0].Initial || v.Spots[0].Href != "#" || v.Spots[0].CenterMob {
		t.Fatalf("边界坐标、首点展开或链接过滤异常: %+v", v.Spots[0])
	}
	if !v.Spots[1].FlipLeft || !v.Spots[1].FlipUp || v.Spots[1].Initial || v.Spots[1].CenterMob {
		t.Fatalf("右下象限浮窗翻转或次点展开标记异常: %+v", v.Spots[1])
	}
	if v.Spots[2].FlipLeft || !v.Spots[2].CenterMob {
		t.Fatalf("中部热点移动端居中标记异常: %+v", v.Spots[2])
	}
}
