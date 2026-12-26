package orderservice

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	fxcontract "go_wp/internal/module/fx/contract"
	fxenums "go_wp/internal/module/fx/enums"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
)

func (s *Service) GetRate(ctx context.Context, req *orderdto.GetRateReq) (res *orderdto.RateResp, err error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if s.fx == nil {
		return nil, fxenums.Err(fxenums.ErrRateNotFound)
	}
	rate, gerr := s.fx.RateAt(ctx, &fxcontract.RateAtReq{
		ProjectID: req.ProjectID, Base: req.BaseCode, Quote: req.QuoteCode,
	})
	if gerr != nil {
		if errors.Is(gerr, fxenums.Err(fxenums.ErrRateNotFound)) {
			// 保留旧行为：未找到时回零值，页面据此提示「未设置汇率」。
			return &orderdto.RateResp{BaseCode: strings.ToUpper(strings.TrimSpace(req.BaseCode)),
				QuoteCode: strings.ToUpper(strings.TrimSpace(req.QuoteCode))}, nil
		}
		return nil, gerr
	}
	return &orderdto.RateResp{
		BaseCode: rate.BaseCode, QuoteCode: rate.QuoteCode,
		Rate:   trimDecimalZeros(rate.Rate),
		RateAt: rate.EffectiveAt, Source: rate.Source,
	}, nil
}

func (s *Service) SetRate(ctx context.Context, req *orderdto.SetRateReq) (res *orderdto.RateResp, err error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	base := strings.ToUpper(strings.TrimSpace(req.BaseCode))
	quote := strings.ToUpper(strings.TrimSpace(req.QuoteCode))
	if base == "" || quote == "" {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}

	rate, ok := new(big.Rat).SetString(strings.TrimSpace(req.Rate))
	if !ok || rate.Sign() <= 0 {
		return nil, fxenums.Err(fxenums.ErrRateInvalid)
	}
	if s.fx == nil {
		return nil, fxenums.Err(fxenums.ErrRateNotFound)
	}
	if _, err := s.fx.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: req.ProjectID, Base: base, Quote: quote, Rate: formatRate(rate),
		OperatorID: req.OperatorID, OperatorName: req.OperatorName,
	}); err != nil {
		return nil, err
	}
	return s.GetRate(ctx, &orderdto.GetRateReq{
		ProjectID: req.ProjectID, BaseCode: base, QuoteCode: quote,
	})
}

func convertCents(cents int64, rate *big.Rat) int64 {
	if rate == nil || cents == 0 {
		return 0
	}
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(cents), rate)

	half := big.NewRat(1, 2)
	if v.Sign() < 0 {
		v.Sub(v, half)
	} else {
		v.Add(v, half)
	}
	q := new(big.Int).Quo(v.Num(), v.Denom())
	if !q.IsInt64() {
		if q.Sign() < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return q.Int64()
}

func trimDecimalZeros(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

func formatRate(r *big.Rat) string {
	if r == nil {
		return "0"
	}
	return trimDecimalZeros(r.FloatString(8))
}

func (s *Service) orderFXSnapshot(ctx context.Context, projectID, currency, base string) (*fxcontract.Rate, error) {
	if strings.EqualFold(currency, base) {
		return nil, nil
	}
	if s.fx == nil {
		return nil, fxenums.Err(fxenums.ErrRateNotFound)
	}
	r, err := s.fx.RateAt(ctx, &fxcontract.RateAtReq{ProjectID: projectID, Base: currency, Quote: base})
	if err != nil {
		return nil, err
	}
	if r == nil || !strings.EqualFold(r.BaseCode, currency) || !strings.EqualFold(r.QuoteCode, base) {
		return nil, fxenums.Err(fxenums.ErrRateNotFound)
	}
	if rate, ok := new(big.Rat).SetString(r.Rate); !ok || rate.Sign() <= 0 {
		return nil, fxenums.Err(fxenums.ErrRateInvalid)
	}
	return r, nil
}

func (s *Service) ConvertedOverview(ctx context.Context, req *orderdto.SalesOverviewReq,
	sales, grossProfit int64) (res *orderdto.ConvertedOverview, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	statuses, _, serr := salesStatuses(req.Status)
	if serr != nil {
		return nil, serr
	}
	projectID := strings.TrimSpace(req.ProjectID)
	filter := ordermodel.OrderSalesFilter{Statuses: statuses}
	base := strings.ToUpper(strings.TrimSpace(orderCurrency()))

	rows, err := s.orders.ListFXOrdersByRange(ctx, projectID, from, to, filter, base)
	if err != nil {
		return nil, err
	}
	unconverted, err := s.orders.CountUnconvertedOrders(ctx, projectID, from, to, filter, base)
	if err != nil {
		return nil, err
	}
	res = &orderdto.ConvertedOverview{
		BaseCurrency: base,

		ConvertedOrders:   0,
		UnconvertedOrders: unconverted,
	}
	for _, row := range rows {
		rate, ok := new(big.Rat).SetString(strings.TrimSpace(row.FXRate))
		if !ok || rate.Sign() <= 0 {

			res.UnconvertedOrders++
			continue
		}
		res.ConvertedSales += convertCents(row.Total, rate)
		res.ConvertedOrders++
	}

	if grossProfit > 0 && sales > 0 {
		ratio := new(big.Rat).SetFrac64(grossProfit, sales)
		res.ConvertedProfit = convertCents(res.ConvertedSales, ratio)
	}
	return res, nil
}
