package mailservice

import (
	"context"
	"errors"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

func (s *Service) SaveAutomation(ctx context.Context, req *maildto.SaveAutomationReq) (res *maildto.AutomationItem, err error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if !validTrigger(req.TriggerType) {
		return nil, mailenums.Err(mailenums.ErrAutomationTriggerInvalid)
	}
	var raw map[string]any
	if len(req.Definition) > 0 {
		if uerr := json.Unmarshal(req.Definition, &raw); uerr != nil {
			return nil, graphInvalidRequestError(uerr.Error())
		}
	}

	def, err := ParseDefinition(raw)
	if err != nil {
		return nil, graphInvalidError(err)
	}
	norm, merr := json.Marshal(def)
	if merr != nil {
		return nil, merr
	}
	var definition mailmodel.JSONMap
	if uerr := json.Unmarshal(norm, &definition); uerr != nil {
		return nil, uerr
	}
	trigger := mailmodel.JSONMap{}
	for k, v := range req.TriggerParams {
		trigger[k] = v
	}

	now := time.Now()
	if req.ID > 0 {
		old, gerr := s.m.GetAutomation(ctx, req.ID)
		if gerr != nil {
			return nil, mailenums.Err(mailenums.ErrAutomationNotFound)
		}
		if !s.AutomationStructureEditable(old.Status) {
			return nil, mailenums.Err(mailenums.ErrAutomationActive)
		}
		fields := map[string]any{
			"name":         strings.TrimSpace(req.Name),
			"description":  nullable(req.Description),
			"trigger_type": req.TriggerType,

			"definition": definition,

			"version":     old.Version + 1,
			"update_time": now,
		}
		if req.TriggerParams != nil {
			fields["trigger_params"] = trigger
		}

		if f := strings.TrimSpace(req.TriggerFrequency); f != "" {
			fields["trigger_frequency"] = f
		}
		if err = s.m.UpdateAutomationFields(ctx, req.ID, fields); err != nil {
			return nil, err
		}
	} else {
		frequency := strings.TrimSpace(req.TriggerFrequency)
		if frequency == "" {
			frequency = mailmodel.TriggerFrequencyEveryTime
		}
		e := &mailmodel.MailAutomationEntity{
			Name:             strings.TrimSpace(req.Name),
			TriggerType:      req.TriggerType,
			TriggerParams:    trigger,
			TriggerFrequency: frequency,
			Definition:       definition,
			Status:           mailmodel.AutomationStatusDraft,
			Version:          1,
			CreateBy:         req.OperatorID,
		}
		if v := strings.TrimSpace(req.Description); v != "" {
			e.Description = &v
		}
		if err = s.m.CreateAutomation(ctx, e); err != nil {
			return nil, err
		}
		req.ID = e.ID
	}
	row, err := s.m.GetAutomation(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return automationItemOf(row), nil
}

func (s *Service) SaveAutomationLayout(ctx context.Context, req *maildto.SaveAutomationLayoutReq) (err error) {
	if req == nil || req.ID == 0 || len(req.Positions) == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	row, gerr := s.m.GetAutomation(ctx, req.ID)
	if gerr != nil {
		return mailenums.Err(mailenums.ErrAutomationNotFound)
	}
	def, derr := ParseDefinition(row.Definition)
	if derr != nil {
		return graphInvalidError(derr)
	}
	changed := false
	for i := range def.Nodes {
		p, ok := req.Positions[def.Nodes[i].Key]
		if !ok {
			continue
		}
		if def.Nodes[i].X == p.X && def.Nodes[i].Y == p.Y {
			continue
		}
		def.Nodes[i].X = p.X
		def.Nodes[i].Y = p.Y
		changed = true
	}
	if !changed {
		return nil
	}
	raw, merr := json.Marshal(def)
	if merr != nil {
		return merr
	}
	var definition mailmodel.JSONMap
	if uerr := json.Unmarshal(raw, &definition); uerr != nil {
		return uerr
	}
	return s.m.UpdateAutomationFields(ctx, req.ID, map[string]any{
		"definition": definition, "update_time": time.Now(),
	})
}

func (s *Service) ListAutomations(ctx context.Context, req *maildto.AutomationListReq) (res *maildto.AutomationListResp, err error) {
	if req == nil {
		req = &maildto.AutomationListReq{}
	}
	page, size := req.Page, req.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 20
	}
	list, total, err := s.m.ListAutomations(ctx, req.Status, pagination.PageOffset(page, size), size)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, size)
	if pg.Page != page && total > 0 {
		list, _, err = s.m.ListAutomations(ctx, req.Status, pagination.PageOffset(pg.Page, size), size)
		if err != nil {
			return nil, err
		}
	}
	res = &maildto.AutomationListResp{Pagination: pg, Items: make([]maildto.AutomationItem, 0, len(list)), Total: total}
	for _, e := range list {
		res.Items = append(res.Items, *automationItemOf(e))
	}
	return res, nil
}

func (s *Service) GetAutomation(ctx context.Context, id uint64) (res *maildto.AutomationItem, err error) {
	row, err := s.m.GetAutomation(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, mailenums.Err(mailenums.ErrAutomationNotFound)
	}
	if err != nil {
		return nil, err
	}
	return automationItemOf(row), nil
}

func (s *Service) SetAutomationStatus(ctx context.Context, req *maildto.SetAutomationStatusReq) (err error) {
	if req == nil || req.ID == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	switch req.Status {
	case mailmodel.AutomationStatusDraft, mailmodel.AutomationStatusActive, mailmodel.AutomationStatusPaused:
	default:
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	row, gerr := s.m.GetAutomation(ctx, req.ID)
	if gerr != nil {
		return mailenums.Err(mailenums.ErrAutomationNotFound)
	}

	if req.Status == mailmodel.AutomationStatusActive {
		var raw map[string]any
		b, _ := json.Marshal(row.Definition)
		_ = json.Unmarshal(b, &raw)
		if _, verr := ParseDefinition(raw); verr != nil {
			return graphInvalidError(verr)
		}
	}
	return s.m.UpdateAutomationFields(ctx, req.ID, map[string]any{
		"status": req.Status, "update_time": time.Now(),
	})
}

func (s *Service) DeleteAutomation(ctx context.Context, id uint64) (err error) {
	_, err = s.DeleteAutomations(ctx, &maildto.DeleteIDsReq{IDs: []uint64{id}})
	return err
}

// DeleteAutomations 整批原子删除自动化：同一事务内先停运行中的实例再删流程；
// 任一条不存在则整批拒绝，逐条原因进 data.items。
func (s *Service) DeleteAutomations(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error) {
	if req == nil || len(req.IDs) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ids, ok := dedupIDs(req.IDs)
	if !ok || len(ids) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	now := time.Now()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.AutomationsByIDsTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if missing := missingIDs(ids, rows, func(a *mailmodel.MailAutomationEntity) uint64 { return a.ID }); len(missing) > 0 {
			return rejectBatch(len(ids), blockedIDs(missing, mailenums.ErrAutomationNotFound))
		}
		for _, id := range ids {
			if serr := s.m.StopRunsOfAutomationTx(ctx, tx, id, now); serr != nil {
				return serr
			}
		}
		var derr error
		deleted, derr = s.m.DeleteAutomationsByIDsTx(ctx, tx, ids)
		if derr != nil {
			return derr
		}
		if deleted != int64(len(ids)) {
			return rejectBatch(len(ids), blockedIDs(ids, mailenums.ErrAutomationNotFound))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

func validTrigger(t string) bool {
	switch t {
	case mailmodel.TriggerManual, mailmodel.TriggerContactCreated, mailmodel.TriggerContactSubscribed,
		mailmodel.TriggerEmailOpened, mailmodel.TriggerEmailClicked, mailmodel.TriggerTagAdded,
		mailmodel.TriggerContactUnsubscribed, mailmodel.TriggerSegmentJoined:
		return true
	}
	return false
}

func automationItemOf(e *mailmodel.MailAutomationEntity) *maildto.AutomationItem {
	item := &maildto.AutomationItem{
		ID:               e.ID,
		Name:             e.Name,
		TriggerType:      e.TriggerType,
		TriggerParams:    map[string]any{},
		TriggerFrequency: e.TriggerFrequency,
		Status:           e.Status,
		Version:          e.Version,
	}
	switch e.Status {
	case mailmodel.AutomationStatusDraft, mailmodel.AutomationStatusPaused:
		item.NextStatus = mailmodel.AutomationStatusActive
	case mailmodel.AutomationStatusActive:
		item.NextStatus = mailmodel.AutomationStatusPaused
	}
	if e.Description != nil {
		item.Description = *e.Description
	}
	for k, v := range e.TriggerParams {
		item.TriggerParams[k] = v
	}
	def := map[string]any{}
	for k, v := range e.Definition {
		def[k] = v
	}
	if b, err := json.Marshal(def); err == nil {
		item.Definition = b
	}
	if parsed, err := ParseDefinition(e.Definition); err == nil {
		item.Entry = parsed.Entry
		for _, n := range parsed.Nodes {
			item.Nodes = append(item.Nodes, maildto.AutomationNodeItem{
				Key: n.Key,

				Type:   n.Type,
				Params: n.Params,

				Out: n.allOutlets(),
				X:   n.X, Y: n.Y,
			})
		}
	}
	if e.CreateTime != nil {
		item.CreateTime = e.CreateTime.Format(time.RFC3339)
	}
	return item
}

func (s *Service) ListAutomationRuns(ctx context.Context, req *maildto.AutomationRunListReq) (res *maildto.AutomationRunListResp, err error) {
	if req == nil {
		req = &maildto.AutomationRunListReq{}
	}
	page, size := req.Page, req.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 20
	}
	statuses := utils.MergeTrimmed(req.Status, req.Statuses)
	rows, total, err := s.m.ListRunRowsMulti(ctx, req.AutomationID, statuses, pagination.PageOffset(page, size), size)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, size)
	if pg.Page != page && total > 0 {
		rows, _, err = s.m.ListRunRowsMulti(ctx, req.AutomationID, statuses, pagination.PageOffset(pg.Page, size), size)
		if err != nil {
			return nil, err
		}
	}
	res = &maildto.AutomationRunListResp{FilterRuns: statuses, Pagination: pg, Items: make([]maildto.AutomationRunItem, 0, len(rows)), Total: total}
	for _, row := range rows {
		res.Items = append(res.Items, runItemOf(row))
	}
	res.Counts, err = s.m.CountRunsByStatus(ctx, req.AutomationID)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) AutomationRunDetail(ctx context.Context, runID uint64) (res *maildto.AutomationRunDetailResp, err error) {
	if runID == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	row, err := s.m.RunRowByID(ctx, runID)
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, mailenums.Err(mailenums.ErrAutomationRunNotFound)
	}
	res = &maildto.AutomationRunDetailResp{
		Run:            runItemOf(row),
		AutomationID:   row.AutomationID,
		AutomationName: row.AutomationName,
		Email:          row.Email,
	}
	if row.Name != nil {
		res.Name = *row.Name
	}

	logs, lerr := s.m.ListNodeLogs(ctx, runID, 200)
	if lerr != nil {
		return nil, lerr
	}
	for _, l := range logs {
		item := maildto.AutomationNodeLogItem{
			NodeKey: l.NodeKey, NodeType: l.NodeType, Status: l.Status,
		}
		if l.Detail != nil {
			item.Detail = *l.Detail
			item.Message = mailenums.DecodeRunMessage(item.Detail)
		}
		if l.CreateTime != nil {
			item.CreateTime = l.CreateTime.Format(time.RFC3339)
		}
		res.Timeline = append(res.Timeline, item)
		if l.Status == mailmodel.NodeStatusOK {
			res.DoneNodes++
		}
	}

	if automation, aerr := s.m.GetAutomation(ctx, row.AutomationID); aerr == nil {
		if def, derr := ParseDefinition(automation.Definition); derr == nil {
			res.TotalNodes = len(def.Nodes)
		}
	}

	res.Explain = explainRun(row, res)
	res.Explanation = mailenums.DecodeRunMessage(res.Explain)
	return res, nil
}

func explainRun(row mailmodel.RunRow, res *maildto.AutomationRunDetailResp) string {

	at := mailenums.EncodeRunText(mailenums.RunKeyEntryNode, nil)
	if row.CurrentNode != nil && *row.CurrentNode != "" {
		at = *row.CurrentNode
	}
	switch row.Status {
	case mailmodel.RunStatusWaiting:
		when := mailenums.EncodeRunText(mailenums.RunKeyWhenUnset, nil)
		if row.NextRunAt != nil {
			when = row.NextRunAt.Format("2006-01-02 15:04")
		}
		return mailenums.EncodeRunText(mailenums.RunKeyWaiting, map[string]string{
			mailenums.RunArgWhen: when, mailenums.RunArgNode: at})
	case mailmodel.RunStatusRunning:
		return mailenums.EncodeRunText(mailenums.RunKeyRunning, map[string]string{mailenums.RunArgNode: at})
	case mailmodel.RunStatusCompleted:
		return mailenums.EncodeRunText(mailenums.RunKeyCompleted,
			map[string]string{mailenums.RunArgCount: strconv.Itoa(res.DoneNodes)})
	case mailmodel.RunStatusStopped:

		if row.ErrorMessage != nil && strings.TrimSpace(*row.ErrorMessage) != "" {
			return mailenums.EncodeRunText(mailenums.RunKeyStoppedWhy,
				map[string]string{mailenums.RunArgReason: *row.ErrorMessage})
		}
		return mailenums.EncodeRunText(mailenums.RunKeyStopped, nil)
	case mailmodel.RunStatusFailed:
		reason := mailenums.EncodeRunText(mailenums.RunKeyReasonUnset, nil)
		if row.ErrorMessage != nil && *row.ErrorMessage != "" {
			reason = *row.ErrorMessage
		}
		return mailenums.EncodeRunText(mailenums.RunKeyFailed, map[string]string{
			mailenums.RunArgNode: at, mailenums.RunArgReason: reason})
	}
	return mailenums.EncodeRunText(mailenums.RunKeyStatusUnkwn,
		map[string]string{mailenums.RunArgStatus: row.Status})
}

func runItemOf(row mailmodel.RunRow) maildto.AutomationRunItem {
	item := maildto.AutomationRunItem{
		ID:           row.ID,
		AutomationID: row.AutomationID,
		ContactID:    row.ContactID,
		Email:        row.Email,
		Status:       row.Status,
	}
	if row.CurrentNode != nil {
		item.CurrentNode = *row.CurrentNode
	}
	if row.ErrorMessage != nil {
		item.ErrorMessage = *row.ErrorMessage
		item.Failure = mailenums.DecodeRunMessage(item.ErrorMessage)
	}
	if row.TriggerEvent != nil {
		item.TriggerEvent = *row.TriggerEvent
	}
	if row.NextRunAt != nil {
		item.NextRunAt = row.NextRunAt.Format(time.RFC3339)
	}
	if row.StartedAt != nil {
		item.StartedAt = row.StartedAt.Format(time.RFC3339)
	}
	if row.FinishedAt != nil {
		item.FinishedAt = row.FinishedAt.Format(time.RFC3339)
	}
	return item
}

const maxStepsPerExecution = 100

func (s *Service) RunAutomation(ctx context.Context, runID uint64) (err error) {
	if runID == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	run, err := s.m.GetRun(ctx, runID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if !runReady(run, time.Now()) {
		return nil
	}

	automation, err := s.m.GetAutomation(ctx, run.AutomationID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err != nil {
		return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, mailenums.EncodeRunText(mailenums.RunKeyAutomationGone, nil))
	}
	def, derr := ParseDefinition(automation.Definition)
	if derr != nil {

		return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, mailenums.EncodeRunText(mailenums.RunKeyDefInvalid, map[string]string{mailenums.RunArgReason: derr.Error()}))
	}
	byKey := make(map[string]AutomationNode, len(def.Nodes))
	for _, n := range def.Nodes {
		byKey[n.Key] = n
	}

	contact, err := s.m.GetContact(ctx, run.ContactID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err != nil {

		return s.terminateRunAt(ctx, run, mailmodel.RunStatusStopped, mailenums.EncodeRunText(mailenums.RunKeyContactGone, nil))
	}

	current := ""
	if run.CurrentNode != nil {
		current = strings.TrimSpace(*run.CurrentNode)
	}
	if current == "" {
		current = def.Entry
	}

	for step := 0; step < maxStepsPerExecution; step++ {
		node, ok := byKey[current]
		if !ok {
			return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, mailenums.EncodeRunText(mailenums.RunKeyNodeGone, map[string]string{mailenums.RunArgNode: current}))
		}

		log := &mailmodel.MailAutomationNodeLogEntity{RunID: runID, NodeKey: node.Key, NodeType: node.Type, Status: mailmodel.NodeStatusOK}
		next := node.outlet(outletNext)
		var due time.Time
		var detail string
		var actionErr error
		if node.Type == NodeTypeEmail || node.Type == NodeTypeWebhook {
			claimed, err := s.claimExternalNode(ctx, log)
			if err != nil || !claimed {
				return err
			}
		}
		switch node.Type {
		case NodeTypeTrigger:
			detail = mailenums.EncodeRunText(mailenums.RunKeyTriggerEntered, nil)
		case NodeTypeDelay:
			mins, _ := toInt(node.Params["minutes"])
			due = time.Now().Add(time.Duration(mins) * time.Minute)
			detail = mailenums.EncodeRunText(mailenums.RunKeyDelayContinue, map[string]string{mailenums.RunArgMinutes: strconv.Itoa(mins)})
		case NodeTypeEmail:
			tplKey := strings.TrimSpace(toString(node.Params["template_key"]))
			locale := strings.TrimSpace(toString(node.Params["locale"]))
			subject := strings.TrimSpace(toString(node.Params["subject"]))
			vars := s.automationVars(ctx, contact, node.Params)
			res, serr := s.SendTemplate(ctx, &maildto.SendTemplateReq{
				TemplateKey: tplKey,
				Locale:      locale,
				To:          contact.Email,
				Vars:        vars,
				ContactID:   contact.ID,
				Subject:     subject,
				Purpose:     string(SendPurposeMarketing),
				AccountID:   nodeAccountID(node.Params),
			})
			suppressed := res != nil && res.Suppressed
			switch {
			case serr != nil:
				actionErr = serr
				log.Status = mailmodel.NodeStatusFailed
				detail = mailenums.EncodeRunText(mailenums.RunKeySendFailed, map[string]string{mailenums.RunArgReason: serr.Error()})
			case suppressed && subject != "":
				detail = mailenums.EncodeRunText(mailenums.RunKeyEmailSuppSubj,
					map[string]string{mailenums.RunArgSubject: subject})
			case suppressed:
				detail = mailenums.EncodeRunText(mailenums.RunKeyEmailSuppress, nil)
			case subject != "":
				detail = mailenums.EncodeRunText(mailenums.RunKeyEmailSentSubj,
					map[string]string{mailenums.RunArgSubject: subject})
			default:
				detail = mailenums.EncodeRunText(mailenums.RunKeyEmailSent, nil)
			}
		case NodeTypeFilter:
			matched, err := s.evalConditions(ctx, contact, node.Params)
			if err != nil {
				return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, err.Error())
			}
			next = node.outlet(outletNo)
			detail = mailenums.EncodeRunText(mailenums.RunKeyBranchNo, nil)
			if matched {
				next = node.outlet(outletYes)
				detail = mailenums.EncodeRunText(mailenums.RunKeyBranchYes, nil)
			}
		case NodeTypeTag:
		// 标签与推进在同一个事务落定。
		case NodeTypeListStatusBranch:
			outlet := listStatusOutlet(contact.Status)
			next = node.outlet(outlet)
			detail = mailenums.EncodeRunText(mailenums.RunKeyBranchOut, map[string]string{mailenums.RunArgStatus: outlet})
		case NodeTypeABTest:
			outlet, err := abOutletOf(run.ID, node)
			if err != nil {
				return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, err.Error())
			}
			next = node.outlet(outlet)
			detail = mailenums.EncodeRunText(mailenums.RunKeyABVariant, map[string]string{mailenums.RunArgVariant: outlet})
		case NodeTypeWebhook:
			status, werr := s.postWebhook(ctx, node)
			detail = mailenums.EncodeRunText(mailenums.RunKeyWebhookOK, map[string]string{mailenums.RunArgStatus: strconv.Itoa(status)})
			if werr != nil {
				log.Status = mailmodel.NodeStatusFailed
				detail = mailenums.EncodeRunText(mailenums.RunKeyWebhookFailed, map[string]string{mailenums.RunArgReason: werr.Error()})
			}
		case NodeTypeEnd:
			next = ""
			detail = mailenums.EncodeRunText(mailenums.RunKeyEnded, nil)
		default:
			return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, mailenums.EncodeRunText(mailenums.RunKeyUnknownNode, map[string]string{mailenums.RunArgType: node.Type}))
		}
		log.Detail = strPtr(detail)
		advanced, err := s.settleRunNode(ctx, log, node, next, due)
		if err != nil {
			return err
		}
		if actionErr != nil || !advanced || next == "" {
			return actionErr
		}
		if !due.IsZero() {
			if qerr := enqueueAutomationRun(runID, due); qerr != nil {
				logger.Scene("mail").With("run_id", runID).With("due", due.Format(time.RFC3339)).With("err", qerr).
					Warn("自动化实例延时入队失败，等待调度器兜底重投")
			}
			return nil
		}
		if node.Type == NodeTypeTag || node.Type == NodeTypeEmail {
			contact = refreshContact(ctx, s, contact)
		}
		current = next
		run.CurrentNode = &next
	}
	return s.terminateRunAt(ctx, run, mailmodel.RunStatusFailed, mailenums.EncodeRunText(mailenums.RunKeyStepsExceeded, nil))
}

func runReady(run *mailmodel.MailAutomationRunEntity, now time.Time) bool {
	return run.Status == mailmodel.RunStatusRunning || run.Status == mailmodel.RunStatusWaiting && run.NextRunAt != nil && !run.NextRunAt.After(now)
}

// 出站前单独提交认领记录。进程在请求后中断时，节点仍标为 waiting，
// 实例没有延时唤醒时间。重复任务不猜测外部结果，须核对服务商记录后处置。
func (s *Service) claimExternalNode(ctx context.Context, log *mailmodel.MailAutomationNodeLogEntity) (bool, error) {
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		run, err := s.m.LockRunTx(ctx, tx, log.RunID)
		if err != nil {
			return err
		}
		if !runReady(run, time.Now()) || run.CurrentNode == nil || *run.CurrentNode != log.NodeKey {
			return nil
		}
		prior, err := s.m.LastNodeLogTx(ctx, tx, log.RunID, log.NodeKey)
		if err != nil || prior.ID != 0 {
			return err
		}
		if err = s.m.UpdateActiveRunTx(ctx, tx, run.ID, map[string]any{"status": mailmodel.RunStatusRunning, "next_run_at": nil, "update_time": time.Now()}); err != nil {
			return err
		}
		log.Status = mailmodel.NodeStatusWaiting
		return s.m.CreateNodeLogTx(ctx, tx, log)
	})
	log.Status = mailmodel.NodeStatusOK
	return log.ID != 0, err
}

// 重新加锁后核对游标，旧任务不能覆盖新的延时或复活已停止实例。
func (s *Service) settleRunNode(ctx context.Context, log *mailmodel.MailAutomationNodeLogEntity, node AutomationNode, next string, due time.Time) (bool, error) {
	advanced := false
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		run, err := s.m.LockRunTx(ctx, tx, log.RunID)
		if err != nil {
			return err
		}
		now := time.Now()
		active := runReady(run, now) && run.CurrentNode != nil && *run.CurrentNode == node.Key
		if log.ID != 0 {
			if err = s.m.FinishNodeLogTx(ctx, tx, log); err != nil {
				return err
			}
		} else if active {
			if node.Type == NodeTypeTag {
				added, removed, err := s.applyTagsTx(ctx, tx, run.ContactID, node.Params)
				if err != nil {
					return err
				}
				log.Detail = strPtr(mailenums.EncodeRunText(mailenums.RunKeyTagsApplied, map[string]string{mailenums.RunArgAdded: tagListText(added), mailenums.RunArgRemoved: tagListText(removed)}))
			}
			if err = s.m.CreateNodeLogTx(ctx, tx, log); err != nil {
				return err
			}
		}
		if !active {
			return nil
		}
		fields := map[string]any{"update_time": now, "status": mailmodel.RunStatusRunning, "next_run_at": nil}
		switch {
		case node.Type == NodeTypeEmail && log.Status == mailmodel.NodeStatusFailed:
			fields["status"] = mailmodel.RunStatusFailed
			fields["error_message"] = log.Detail
			fields["finished_at"] = now
		case next == "":
			fields["status"] = mailmodel.RunStatusCompleted
			fields["finished_at"] = now
		default:
			fields["current_node"] = next
			if !due.IsZero() {
				fields["status"] = mailmodel.RunStatusWaiting
				fields["next_run_at"] = due
			}
		}
		advanced = true
		return s.m.UpdateActiveRunTx(ctx, tx, run.ID, fields)
	})
	return advanced, err
}

// 失败路径也要持锁核对原游标；已推进、已停用或已在外部执行的节点不能被旧任务覆盖。
func (s *Service) terminateRunAt(ctx context.Context, expected *mailmodel.MailAutomationRunEntity, status, reason string) error {
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		row, err := s.m.LockRunTx(ctx, tx, expected.ID)
		if err != nil {
			return err
		}
		now := time.Now()
		if !runReady(row, now) || row.CurrentNode == nil || expected.CurrentNode == nil || *row.CurrentNode != *expected.CurrentNode {
			return nil
		}
		previous, err := s.m.LastNodeLogTx(ctx, tx, row.ID, *row.CurrentNode)
		if err != nil || previous.Status == mailmodel.NodeStatusWaiting {
			return err
		}
		return s.m.UpdateActiveRunTx(ctx, tx, row.ID, map[string]any{"status": status, "error_message": reason, "finished_at": now, "update_time": now, "next_run_at": nil})
	})
}

func (s *Service) applyTagsTx(ctx context.Context, tx *gorm.DB, contactID uint64, params map[string]any) (added, removed []string, err error) {
	add := toStringSlice(params["add"])
	remove := toStringSlice(params["remove"])
	if len(add) == 0 && len(remove) == 0 {
		return nil, nil, nil
	}

	current, lerr := s.m.LockContactTagsTx(ctx, tx, contactID)
	if lerr != nil {
		return nil, nil, lerr
	}
	present := make(map[string]bool, len(current))
	for _, t := range current {
		present[t] = true
	}
	removeSet := make(map[string]bool, len(remove))
	for _, t := range remove {
		removeSet[t] = true
	}
	nextAdded := make([]string, 0, len(add))
	nextRemoved := make([]string, 0, len(remove))
	next := make([]string, 0, len(current)+len(add))
	for _, t := range current {
		if removeSet[t] {
			nextRemoved = append(nextRemoved, t)
			continue
		}
		next = append(next, t)
	}
	for _, t := range add {
		if present[t] {
			continue
		}
		next = append(next, t)
		nextAdded = append(nextAdded, t)
	}
	if len(nextAdded) == 0 && len(nextRemoved) == 0 {
		return nil, nil, nil
	}
	if uerr := s.m.UpdateContactFieldsTx(ctx, tx, contactID, map[string]any{
		"tags": mailmodel.StringArray(next), "update_time": time.Now(),
	}); uerr != nil {
		return nil, nil, uerr
	}
	return nextAdded, nextRemoved, nil
}

func (s *Service) automationVars(ctx context.Context, contact *mailmodel.MailContactEntity, params map[string]any) map[string]any {
	vars := map[string]any{
		"email": contact.Email,
		"name":  displayNameOf(contact),
	}
	if contact.Name != nil {
		vars["name"] = *contact.Name
	}
	if extra, ok := params["vars"].(map[string]any); ok {
		for k, v := range extra {
			vars[k] = v
		}
	}
	return vars
}

func displayNameOf(c *mailmodel.MailContactEntity) string {
	if c.Name != nil && strings.TrimSpace(*c.Name) != "" {
		return strings.TrimSpace(*c.Name)
	}
	at := strings.Index(c.Email, "@")
	if at > 0 {
		return c.Email[:at]
	}
	return c.Email
}

// nodeAccountID 读取邮件节点可选绑定的发信账号；未配置返回 0（由发送出口按用途兜底）。
func nodeAccountID(params map[string]any) uint64 {
	if len(params) == 0 {
		return 0
	}
	if n, ok := toInt(params["account_id"]); ok && n > 0 {
		return uint64(n)
	}
	return 0
}

func (s *Service) AutomationCanvasMeta(ctx context.Context, item *maildto.AutomationItem) (maildto.AutomationCanvasMeta, error) {

	accounts, err := s.m.ListAccounts(ctx, "marketing", false)
	if err != nil {
		return maildto.AutomationCanvasMeta{}, err
	}
	nodeTypes := make([]maildto.AutomationNodeType, 0, len(mailenums.AutomationNodeTypes))
	for _, o := range mailenums.AutomationNodeTypes {
		nodeTypes = append(nodeTypes, maildto.AutomationNodeType{Value: o.Value, Outlets: mailenums.AutomationNodeTypeOutlets(o.Value)})
	}
	var tplOpts []maildto.AutomationTemplateOption
	tpls, err := s.ListTemplates(ctx, "")
	if err != nil {
		return maildto.AutomationCanvasMeta{}, err
	}
	seen := make(map[string]struct{}, len(tpls))
	for _, t := range tpls {
		if t == nil || t.TemplateKey == "" {
			continue
		}
		if _, ok := seen[t.TemplateKey]; ok {
			continue
		}
		seen[t.TemplateKey] = struct{}{}
		name := strings.TrimSpace(t.Name)
		if name == "" {
			name = t.TemplateKey
		}
		tplOpts = append(tplOpts, maildto.AutomationTemplateOption{Key: t.TemplateKey, Name: name})
	}
	knownTags, err := s.ListContactTags(ctx)
	if err != nil {
		return maildto.AutomationCanvasMeta{}, err
	}
	return maildto.AutomationCanvasMeta{
		AutomationID: item.ID, Name: item.Name, Description: item.Description,
		TriggerType: item.TriggerType, TriggerParams: item.TriggerParams, TriggerFrequency: item.TriggerFrequency,
		Entry: item.Entry, Status: item.Status, Version: item.Version, IsNew: item.ID == 0,
		StructureEditable: s.AutomationStructureEditable(item.Status), NodeTypes: nodeTypes, HasMarketingAccount: len(accounts) > 0,
		Templates: tplOpts, KnownTags: knownTags,
	}, nil
}
