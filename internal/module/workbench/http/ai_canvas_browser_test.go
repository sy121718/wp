package workbenchhttp

import "testing"

func TestEditorAICanvasBrowser(t *testing.T) {
	runButtonCanvasBrowser(t, "ai_canvas_browser.cjs", "AI-CANVAS-OK", true)
}
