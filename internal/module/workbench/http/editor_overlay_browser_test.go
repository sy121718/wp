package workbenchhttp

import "testing"

func TestEditorOverlayBrowser(t *testing.T) {
	runEditorHostBrowser(t, "editor_overlay_browser.cjs", "EDITOR-OVERLAY-OK")
}
