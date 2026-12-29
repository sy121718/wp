package projecthttp

import (
	"testing"

	projectdto "go_wp/internal/module/project/dto"
	"go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
)

func TestWorkbenchGlobalPanelReportsContrastWarnings(t *testing.T) {
	raw := json.RawMessage(`{"colors":{"text":"#cccccc","background":"#ffffff","heading":"#111111"}}`)
	view, err := projectservice.WorkbenchGlobal(projectdto.GlobalPanelReq{ThemeID: "t1", Settings: raw})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ContrastWarnings) == 0 || view.ContrastWarnings[0].Pair != "text/background" {
		t.Fatalf("低对比正文应产生可读性告警，got %+v", view.ContrastWarnings)
	}
}

func TestThemeContrastWarningsViewSkipsHighContrast(t *testing.T) {
	view, err := projectservice.WorkbenchGlobal(projectdto.GlobalPanelReq{ThemeID: "t1", Settings: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if got := view.ContrastWarnings; len(got) != 0 {
		t.Fatalf("空白主题不应产生告警，got %+v", got)
	}
}
