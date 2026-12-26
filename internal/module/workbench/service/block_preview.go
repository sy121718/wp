package service

import (
	"context"
	"strconv"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	workbenchenums "go_wp/internal/module/workbench/enums"
)

func (s *Service) BlockDraftForPreview(ctx context.Context, req *workbenchdto.BlockPreviewDraftReq) (*blockcontract.BlockResp, error) {
	version, err := strconv.ParseInt(strings.TrimSpace(req.ExpectedVersion), 10, 64)
	if err != nil || version < 1 || strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.ProjectID) == "" || strings.TrimSpace(req.DraftDocument) == "" {
		return nil, workbenchenums.PreviewError(workbenchenums.ErrDraftDecodeFailed)
	}
	block, err := s.BlockByID(ctx, strings.TrimSpace(req.ID))
	if err != nil {
		return nil, err
	}
	if block == nil || block.ProjectID != strings.TrimSpace(req.ProjectID) {
		return nil, workbenchenums.PreviewError(workbenchenums.ErrBlockNotFound)
	}
	if block.Version != version {
		return nil, workbenchenums.PreviewError(workbenchenums.ErrDraftVersionStale)
	}
	return block, nil
}
