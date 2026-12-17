package multi

import (
	"testing"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/jettest"
)

func TestZeroLoaders(t *testing.T) {
	const fileName = "does-not-exists.jet"
	l := NewLoader()
	if _, err := l.Open("does-not-exist.jet"); err == nil {
		t.Fatal("Open should have returned an error but didn't.")
	}
	ok := l.Exists(fileName)
	if ok {
		t.Fatal("Exists called on an empty file system should have returned empty and false but reported true")
	}
}

func TestTwoLoaders(t *testing.T) {
	osFSLoader := jet.NewOSFileSystemLoader("./testData")
	fallbackLoader := jet.NewOSFileSystemLoader("../../testData")
	l := NewLoader(osFSLoader, fallbackLoader)
	set := jet.NewSet(l)
	jettest.RunWithSet(t, set, nil, nil, "resolve/simple.jet", "simple.jet")
	jettest.RunWithSet(t, set, nil, nil, "base.jet", "")
	jettest.RunWithSet(t, set, nil, nil, "simple2", "simple2\n")
}
