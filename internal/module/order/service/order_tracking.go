package orderservice

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	projectcontract "go_wp/internal/module/project/contract"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

const (
	trackingMaxBytes = 256 << 10
	trackingMaxRows  = 500
)

var trackingScientific = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?[Ee][+-]?[0-9]+$`)

func (s *Service) PreviewTracking(ctx context.Context, req *orderdto.TrackingUploadReq) (*orderdto.TrackingBatch, error) {
	if req == nil || req.File == nil || !strings.EqualFold(filepath.Ext(req.File.Filename), ".csv") {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	if req.File.Size > trackingMaxBytes {
		return nil, orderenums.Err(orderenums.ErrTrackingSize)
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	data, err := io.ReadAll(io.LimitReader(file, trackingMaxBytes+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	return s.trackingBatch(ctx, req.ProjectID, string(data), "", 0)
}

func (s *Service) ApplyTracking(ctx context.Context, req *orderdto.TrackingApplyReq, operatorID uint64) (*orderdto.TrackingBatch, error) {
	if req == nil || operatorID == 0 || len(req.Revision) != 64 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return s.trackingBatch(ctx, req.ProjectID, req.CSV, req.Revision, operatorID)
}

func parseTrackingCSV(data string) (*orderdto.TrackingBatch, error) {
	if len(data) > trackingMaxBytes {
		return nil, orderenums.Err(orderenums.ErrTrackingSize)
	}
	if !utf8.ValidString(data) || strings.ContainsRune(data, 0) {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	data = strings.ReplaceAll(strings.TrimPrefix(data, "\ufeff"), "\r\n", "\n")
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil || !slices.Equal(header, []string{"order_no", "tracking_no", "status", "occurred_at", "location", "detail"}) {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	out := &orderdto.TrackingBatch{CSV: data}
	for {
		fields, e := r.Read()
		if e == io.EOF {
			break
		}
		if len(out.Rows) >= trackingMaxRows {
			return nil, orderenums.Err(orderenums.ErrTrackingCSV)
		}
		if e != nil {
			if pe, ok := e.(*csv.ParseError); ok {
				out.Rows = append(out.Rows, orderdto.TrackingRow{Line: pe.StartLine, Issue: "columns"})
				break
			}
			return nil, orderenums.Err(orderenums.ErrTrackingCSV)
		}
		line, _ := r.FieldPos(0)
		row := orderdto.TrackingRow{Line: line}
		if len(fields) != 6 {
			row.Issue = "columns"
		} else {
			for i, v := range fields {
				fields[i] = strings.TrimSpace(v)
			}
			row.OrderNo, row.TrackingNo, row.Status, row.Location, row.Detail = fields[0], fields[1], fields[2], fields[4], fields[5]
			at, err := time.Parse(time.RFC3339, fields[3])
			switch {
			case row.OrderNo == "" || len(row.OrderNo) > 160 || row.TrackingNo == "" || len(row.TrackingNo) > 512 || trackingScientific.MatchString(row.TrackingNo):
				row.Issue = "identifier"
			case len(row.Location) > 400 || len(row.Detail) > 2000 || strings.IndexFunc(strings.Join(fields, ""), unicode.IsControl) >= 0:
				row.Issue = "fields"
			case !slices.Contains([]string{"picked_up", "in_transit", "out_for_delivery", "delivered", "exception", "returned"}, row.Status):
				row.Issue = "status"
			case err != nil || at.Year() < 1970 || at.Nanosecond()%1000 != 0 || at.After(time.Now().Add(5*time.Minute)):
				row.Issue = "time"
			default:
				row.OccurredAt = at.UTC()
			}
		}
		out.Rows = append(out.Rows, row)
	}
	if len(out.Rows) == 0 {
		return nil, orderenums.Err(orderenums.ErrTrackingCSV)
	}
	return out, nil
}

type trackingPair struct{ OrderNo, TrackingNo string }
type trackingSource struct {
	OrderID           uint64
	Kind, ID, Carrier string
}
type trackingMoment struct {
	Kind, ID string
	At       int64
}

func (s *Service) trackingBatch(ctx context.Context, project, data, revision string, operatorID uint64) (*orderdto.TrackingBatch, error) {
	if uuid.Validate(project) != nil {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if !s.enabledFeatures(project, "").Has(projectcontract.FeatureTracking) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	ids, err := s.projectIDs(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(ids, project) {
		return nil, orderenums.Err(orderenums.ErrActionDenied)
	}
	out, err := parseTrackingCSV(data)
	if err != nil {
		return nil, err
	}
	out.ProjectID = project
	var orders, tracks []string
	var times []time.Time
	for _, row := range out.Rows {
		if row.Issue != "" {
			out.Invalid++
			continue
		}
		orders = append(orders, row.OrderNo)
		tracks = append(tracks, row.TrackingNo)
		times = append(times, row.OccurredAt)
	}
	apply := revision != ""
	if len(orders) == 0 {
		if apply {
			return nil, orderenums.Err(orderenums.ErrTrackingCSV)
		}
		return out, nil
	}
	return rls.InProjectScopeTx(ctx, s.orders.DB(ctx), project, func(tx *gorm.DB) (*orderdto.TrackingBatch, error) {
		heads, err := s.orders.TrackingOrdersTx(ctx, tx, project, orders, apply)
		if err != nil {
			return nil, err
		}
		names := make(map[uint64]string, len(heads))
		orderIDs := make([]uint64, 0, len(heads))
		for _, head := range heads {
			if !s.enabledFeatures(project, ptrString(head.SourceSiteID)).Has(projectcontract.FeatureTracking) {
				return nil, orderenums.Err(orderenums.ErrActionDenied)
			}
			names[head.ID] = head.OrderNo
			orderIDs = append(orderIDs, head.ID)
		}
		shipments, err := s.shipments.TrackingShipmentsTx(ctx, tx, project, orderIDs, tracks)
		if err != nil {
			return nil, err
		}
		plans, err := s.orders.TrackingPackagesTx(ctx, tx, project, orderIDs, tracks)
		if err != nil {
			return nil, err
		}
		history, err := s.orders.TrackingEventsTx(ctx, tx, project, orderIDs, times)
		if err != nil {
			return nil, err
		}
		sources := map[trackingPair][]trackingSource{}
		for _, ship := range shipments {
			key := trackingPair{names[ship.OrderID], ship.TrackingNo}
			sources[key] = append(sources[key], trackingSource{ship.OrderID, "shipment", ship.ID, ship.CarrierName})
		}
		for _, plan := range plans {
			if plan.Status != "packed" {
				continue
			}
			key := trackingPair{names[plan.OrderID], plan.TrackingNo}
			sources[key] = append(sources[key], trackingSource{plan.OrderID, "package", plan.ID, plan.CarrierName})
		}
		pending, err := matchTrackingRows(out, sources, history, operatorID)
		if err != nil {
			return nil, err
		}
		if apply {
			if out.Invalid != 0 || out.Revision != revision {
				return nil, orderenums.Err(orderenums.ErrTrackingStale)
			}
			if len(pending) > 0 {
				if err = s.orders.CreateTrackingBatchTx(ctx, tx, pending); err != nil {
					return nil, err
				}
			}
			out.Applied = true
		}
		return out, nil
	})
}

// 同一发运在同一时点只能有一个事件。相同内容可以重放，冲突不能覆盖历史。
func matchTrackingRows(out *orderdto.TrackingBatch, sources map[trackingPair][]trackingSource, history []ordermodel.TrackingEventEntity, operator uint64) ([]ordermodel.TrackingEventEntity, error) {
	seen := map[trackingMoment]ordermodel.TrackingEventEntity{}
	for _, event := range history {
		seen[trackingMoment{event.SourceKind, event.SourceID, event.OccurredAt.UnixMicro()}] = event
	}
	var pending []ordermodel.TrackingEventEntity
	var bindings []trackingSource
	for i := range out.Rows {
		row := &out.Rows[i]
		if row.Issue != "" {
			continue
		}
		matches := sources[trackingPair{row.OrderNo, row.TrackingNo}]
		if len(matches) != 1 {
			row.Issue = "unmatched"
			out.Invalid++
			continue
		}
		src := matches[0]
		bindings = append(bindings, src)
		row.CarrierName = src.Carrier
		key := trackingMoment{src.Kind, src.ID, row.OccurredAt.UnixMicro()}
		if prev, ok := seen[key]; ok {
			if prev.TrackingNo != row.TrackingNo || prev.Status != row.Status || prev.Location != row.Location || prev.Detail != row.Detail {
				row.Issue = "conflict"
				out.Invalid++
			} else {
				row.Duplicate = true
				out.Existing++
			}
			continue
		}
		event := ordermodel.TrackingEventEntity{ProjectID: out.ProjectID, OrderID: src.OrderID, SourceKind: src.Kind, SourceID: src.ID, TrackingNo: row.TrackingNo, CarrierName: src.Carrier, OccurredAt: row.OccurredAt, Status: row.Status, Location: row.Location, Detail: row.Detail, OperatorID: operator}
		seen[key] = event
		pending = append(pending, event)
	}
	out.New = len(pending)
	out.CanApply = operator == 0 && out.Invalid == 0 && out.New > 0
	if out.Invalid == 0 {
		// 绑定预览的工程、原始输入及真实发运身份，冲销重发后即使沿用运单号也需重新预览。
		raw, err := json.Marshal(struct {
			Project, CSV string
			Sources      []trackingSource
		}{out.ProjectID, out.CSV, bindings})
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(raw)
		out.Revision = hex.EncodeToString(digest[:])
	}
	return pending, nil
}
