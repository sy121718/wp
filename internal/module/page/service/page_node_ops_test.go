package pageservice

import (
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func samplePageTree() *builder.Page {
	return &builder.Page{
		Root: []*core.Node{
			{
				ID:   "sec-1",
				Type: "core.container",
				Children: []*core.Node{
					{ID: "txt-1", Type: "core.text", Props: json.RawMessage(`{"text":"Old","align":"left"}`)},
					{ID: "box-1", Type: "core.container", Children: []*core.Node{
						{ID: "leaf-1", Type: "core.text", Props: json.RawMessage(`{"text":"Leaf"}`)},
					}},
				},
			},
			{ID: "sec-2", Type: "core.container"},
		},
	}
}

func TestPageNodeOps_TreeMutations(t *testing.T) {
	t.Run("insert with parentId and index", func(t *testing.T) {
		doc := samplePageTree()
		idx := 0
		id, err := applyInsertNode(doc, &pagedto.NodeInsertReq{
			ParentID: "sec-1",
			Index:    &idx,
			Node:     json.RawMessage(`{"id":"btn-1","type":"core.button","props":{"label":"Buy"}}`),
		})
		if err != nil || id != "btn-1" {
			t.Fatalf("unexpected insert result id=%q err=%v", id, err)
		}
		if doc.Root[0].Children[0].ID != "btn-1" {
			t.Fatalf("expected btn-1 at index 0, got %s", doc.Root[0].Children[0].ID)
		}
	})

	t.Run("patch merges props without dropping untouched keys", func(t *testing.T) {
		doc := samplePageTree()
		if err := applyPatchNode(doc, &pagedto.NodePatchReq{
			NodeID: "txt-1",
			Props:  map[string]any{"text": "New"},
		}); err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(doc.Root[0].Children[0].Props, &got); err != nil {
			t.Fatal(err)
		}
		if got["text"] != "New" || got["align"] != "left" {
			t.Fatalf("expected merged props, got %+v", got)
		}
	})

	t.Run("move forbids cycle into self or descendant", func(t *testing.T) {
		doc := samplePageTree()
		if err := applyMoveNode(doc, &pagedto.NodeMoveReq{NodeID: "box-1", TargetParentID: "leaf-1"}); err == nil {
			t.Fatal("expected cycle error when moving into descendant")
		}
		if err := applyMoveNode(doc, &pagedto.NodeMoveReq{NodeID: "box-1", TargetParentID: "box-1"}); err == nil {
			t.Fatal("expected cycle error when moving into self")
		}
		if err := applyMoveNode(doc, &pagedto.NodeMoveReq{NodeID: "leaf-1", TargetParentID: "sec-2"}); err != nil {
			t.Fatalf("valid move failed: %v", err)
		}
		if len(doc.Root[1].Children) != 1 || doc.Root[1].Children[0].ID != "leaf-1" {
			t.Fatalf("expected leaf-1 moved to sec-2")
		}
	})

	t.Run("delete forbids root and sole top-level node", func(t *testing.T) {
		doc := &builder.Page{Root: []*core.Node{{ID: "only-root", Type: "core.container"}}}
		if err := applyDeleteNode(doc, &pagedto.NodeDeleteReq{NodeID: "root"}); err == nil {
			t.Fatal("expected error deleting root")
		}
		if err := applyDeleteNode(doc, &pagedto.NodeDeleteReq{NodeID: "only-root"}); err == nil {
			t.Fatal("expected error deleting sole top-level root node")
		}
		doc2 := samplePageTree()
		if err := applyDeleteNode(doc2, &pagedto.NodeDeleteReq{NodeID: "txt-1"}); err != nil {
			t.Fatalf("expected delete txt-1 ok, got %v", err)
		}
		if findNodeByID(doc2.Root, "txt-1") != nil {
			t.Fatal("txt-1 should be removed")
		}
	})
}
