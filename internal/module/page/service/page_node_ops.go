package pageservice

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

func invalidNodeOpErr(detail string) error {
	return facing.WithStatus(fmt.Errorf("%w: %s", ErrInvalidParam, detail), http.StatusBadRequest)
}

func nodeNotFoundErr(nodeID string) error {
	return facing.WithStatus(fmt.Errorf("%w: node %s not found", ErrInvalidParam, nodeID), http.StatusNotFound)
}

func (s *Service) loadPageForNodeOp(ctx context.Context, projectID, pageID string, expectedVersion int64) (*pagedto.PageResp, *builder.Page, error) {
	if s == nil {
		return nil, nil, ErrInvalidParam
	}
	page, err := s.Detail(ctx, &pagedto.DetailReq{ProjectID: strings.TrimSpace(projectID), ID: strings.TrimSpace(pageID)})
	if err != nil {
		return nil, nil, err
	}
	if expectedVersion != page.DraftVersion {
		return nil, nil, ErrDraftVersionConflict
	}
	doc, perr := builder.ParsePage(page.DraftDocument)
	if perr != nil {
		return nil, nil, ErrInvalidDocument
	}
	return page, doc, nil
}

func (s *Service) commitOrPreviewNodeOp(ctx context.Context, page *pagedto.PageResp, doc *builder.Page,
	nodeID, summary string, diff any, expectedVersion int64, dryRun bool) (*pagedto.NodeOpPreviewResp, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, ErrInvalidDocument
	}
	_, validatedDoc, err := validateDraft(page.DraftPath, raw)
	if err != nil {
		return nil, err
	}
	previewURL := fmt.Sprintf("/admin/workbench?projectId=%s&pageId=%s", page.ProjectID, page.ID)
	if dryRun {
		return &pagedto.NodeOpPreviewResp{
			DryRun:       true,
			PageID:       page.ID,
			DraftVersion: page.DraftVersion,
			NodeID:       nodeID,
			Summary:      summary,
			DiffPreview:  diff,
			PreviewURL:   previewURL,
		}, nil
	}
	saved, err := s.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              page.ID,
		ExpectedVersion: expectedVersion,
		DraftPath:       page.DraftPath,
		DraftDocument:   validatedDoc,
	})
	if err != nil {
		return nil, err
	}
	return &pagedto.NodeOpPreviewResp{
		DryRun:       false,
		PageID:       saved.ID,
		DraftVersion: saved.DraftVersion,
		NodeID:       nodeID,
		Summary:      summary,
		DiffPreview:  diff,
		PreviewURL:   previewURL,
		Page:         saved,
	}, nil
}

// InsertNode 在页面草稿树的指定父节点和索引位置插入组件节点，支持 dryRun 预演与 expectedVersion 乐观锁。
func (s *Service) InsertNode(ctx context.Context, pageID string, req *pagedto.NodeInsertReq, dryRun bool) (*pagedto.NodeOpPreviewResp, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	page, doc, err := s.loadPageForNodeOp(ctx, req.ProjectID, pageID, req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	insertedID, err := applyInsertNode(doc, req)
	if err != nil {
		return nil, err
	}
	return s.commitOrPreviewNodeOp(ctx, page, doc, insertedID,
		fmt.Sprintf("Insert node %s into page %s", insertedID, page.DraftPath),
		map[string]any{"op": "insert", "nodeId": insertedID, "parentId": req.ParentID, "index": req.Index},
		req.ExpectedVersion, dryRun)
}

// PatchNode 局部修改页面草稿树中单个节点的 Props 或元信息，支持 dryRun 预演与 expectedVersion 乐观锁。
func (s *Service) PatchNode(ctx context.Context, pageID string, req *pagedto.NodePatchReq, dryRun bool) (*pagedto.NodeOpPreviewResp, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	page, doc, err := s.loadPageForNodeOp(ctx, req.ProjectID, pageID, req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	if err := applyPatchNode(doc, req); err != nil {
		return nil, err
	}
	return s.commitOrPreviewNodeOp(ctx, page, doc, req.NodeID,
		fmt.Sprintf("Patch node %s on page %s", req.NodeID, page.DraftPath),
		map[string]any{"op": "patch", "nodeId": req.NodeID, "props": req.Props},
		req.ExpectedVersion, dryRun)
}

// MoveNode 在页面草稿树内移动节点到目标父节点及索引位置（拒绝环路），支持 dryRun 预演。
func (s *Service) MoveNode(ctx context.Context, pageID string, req *pagedto.NodeMoveReq, dryRun bool) (*pagedto.NodeOpPreviewResp, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	page, doc, err := s.loadPageForNodeOp(ctx, req.ProjectID, pageID, req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	if err := applyMoveNode(doc, req); err != nil {
		return nil, err
	}
	return s.commitOrPreviewNodeOp(ctx, page, doc, req.NodeID,
		fmt.Sprintf("Move node %s to parent %q on page %s", req.NodeID, req.TargetParentID, page.DraftPath),
		map[string]any{"op": "move", "nodeId": req.NodeID, "targetParentId": req.TargetParentID, "targetIndex": req.TargetIndex},
		req.ExpectedVersion, dryRun)
}

// DeleteNode 从页面草稿树中删除非根节点，支持 dryRun 预演与 expectedVersion 乐观锁。
func (s *Service) DeleteNode(ctx context.Context, pageID string, req *pagedto.NodeDeleteReq, dryRun bool) (*pagedto.NodeOpPreviewResp, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	page, doc, err := s.loadPageForNodeOp(ctx, req.ProjectID, pageID, req.ExpectedVersion)
	if err != nil {
		return nil, err
	}
	if err := applyDeleteNode(doc, req); err != nil {
		return nil, err
	}
	return s.commitOrPreviewNodeOp(ctx, page, doc, req.NodeID,
		fmt.Sprintf("Delete node %s from page %s", req.NodeID, page.DraftPath),
		map[string]any{"op": "delete", "nodeId": req.NodeID},
		req.ExpectedVersion, dryRun)
}

func applyInsertNode(doc *builder.Page, req *pagedto.NodeInsertReq) (string, error) {
	if doc == nil || req == nil || len(req.Node) == 0 {
		return "", ErrInvalidParam
	}
	var node core.Node
	if err := json.Unmarshal(req.Node, &node); err != nil {
		return "", invalidNodeOpErr("invalid node JSON")
	}
	node.Type = strings.TrimSpace(node.Type)
	if node.Type == "" {
		return "", invalidNodeOpErr("node.type is required")
	}
	node.ID = strings.TrimSpace(node.ID)
	if node.ID == "" {
		node.ID = uuid.NewString()
	}
	if findNodeByID(doc.Root, node.ID) != nil {
		return "", facing.WithStatus(fmt.Errorf("%w: duplicate nodeId %s", pageenums.Err(pageenums.ErrInvalidParam), node.ID), http.StatusConflict)
	}
	parentID := strings.TrimSpace(req.ParentID)
	targetSlice := &doc.Root
	if parentID != "" {
		parent := findNodeByID(doc.Root, parentID)
		if parent == nil {
			return "", nodeNotFoundErr(parentID)
		}
		targetSlice = &parent.Children
	}
	*targetSlice = insertSliceNode(*targetSlice, &node, req.Index)
	return node.ID, nil
}

func applyPatchNode(doc *builder.Page, req *pagedto.NodePatchReq) error {
	if doc == nil || req == nil {
		return ErrInvalidParam
	}
	nodeID := strings.TrimSpace(req.NodeID)
	node := findNodeByID(doc.Root, nodeID)
	if node == nil {
		return nodeNotFoundErr(nodeID)
	}
	if len(req.Props) > 0 {
		props := map[string]any{}
		if len(node.Props) > 0 && string(node.Props) != "null" {
			if err := json.Unmarshal(node.Props, &props); err != nil {
				return invalidNodeOpErr("existing props is not a JSON object")
			}
		}
		for k, v := range req.Props {
			props[k] = v
		}
		raw, err := json.Marshal(props)
		if err != nil {
			return invalidNodeOpErr("failed to encode merged props")
		}
		node.Props = raw
	}
	if req.Name != nil {
		node.Name = *req.Name
	}
	if req.Hidden != nil {
		node.Hidden = *req.Hidden
	}
	if req.Locked != nil {
		node.Locked = *req.Locked
	}
	return nil
}

func applyMoveNode(doc *builder.Page, req *pagedto.NodeMoveReq) error {
	if doc == nil || req == nil {
		return ErrInvalidParam
	}
	nodeID := strings.TrimSpace(req.NodeID)
	targetParentID := strings.TrimSpace(req.TargetParentID)
	if nodeID == "" || nodeID == "root" {
		return invalidNodeOpErr("cannot move root")
	}
	if nodeID == targetParentID {
		return invalidNodeOpErr("cannot move node into itself")
	}
	srcSlice, srcIdx, moving := findNodeParent(doc.Root, nodeID, &doc.Root)
	if moving == nil || srcSlice == nil {
		return nodeNotFoundErr(nodeID)
	}
	if targetParentID != "" {
		if nodeContainsID(moving, targetParentID) {
			return invalidNodeOpErr("cannot move node into its descendant")
		}
		if findNodeByID(doc.Root, targetParentID) == nil {
			return nodeNotFoundErr(targetParentID)
		}
	}
	// Remove from source slice first.
	*srcSlice = append((*srcSlice)[:srcIdx], (*srcSlice)[srcIdx+1:]...)

	destSlice := &doc.Root
	if targetParentID != "" {
		parent := findNodeByID(doc.Root, targetParentID)
		destSlice = &parent.Children
	}
	*destSlice = insertSliceNode(*destSlice, moving, req.TargetIndex)
	return nil
}

func applyDeleteNode(doc *builder.Page, req *pagedto.NodeDeleteReq) error {
	if doc == nil || req == nil {
		return ErrInvalidParam
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" || nodeID == "root" {
		return invalidNodeOpErr("cannot delete root node")
	}
	if len(doc.Root) == 1 && doc.Root[0] != nil && doc.Root[0].ID == nodeID {
		return invalidNodeOpErr("cannot delete sole root node")
	}
	srcSlice, srcIdx, target := findNodeParent(doc.Root, nodeID, &doc.Root)
	if target == nil || srcSlice == nil {
		return nodeNotFoundErr(nodeID)
	}
	*srcSlice = append((*srcSlice)[:srcIdx], (*srcSlice)[srcIdx+1:]...)
	return nil
}

func insertSliceNode(slice []*core.Node, node *core.Node, index *int) []*core.Node {
	if index == nil || *index >= len(slice) {
		return append(slice, node)
	}
	idx := *index
	if idx < 0 {
		idx = 0
	}
	out := make([]*core.Node, 0, len(slice)+1)
	out = append(out, slice[:idx]...)
	out = append(out, node)
	out = append(out, slice[idx:]...)
	return out
}

func findNodeByID(nodes []*core.Node, id string) *core.Node {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.ID == id {
			return n
		}
		if hit := findNodeByID(n.Children, id); hit != nil {
			return hit
		}
	}
	return nil
}

func findNodeParent(nodes []*core.Node, id string, currentSlice *[]*core.Node) (*[]*core.Node, int, *core.Node) {
	for i, n := range nodes {
		if n == nil {
			continue
		}
		if n.ID == id {
			return currentSlice, i, n
		}
		if s, idx, hit := findNodeParent(n.Children, id, &n.Children); hit != nil {
			return s, idx, hit
		}
	}
	return nil, -1, nil
}

func nodeContainsID(root *core.Node, id string) bool {
	if root == nil {
		return false
	}
	if root.ID == id {
		return true
	}
	return findNodeByID(root.Children, id) != nil
}
