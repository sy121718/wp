package sysconfigservice

import (
	"context"
	"errors"
	"fmt"
	commerceport "go_wp/internal/builder/commerceport"
	"sort"
	"strings"
	"time"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
)

type checkoutCountriesEntry struct {
	items   []commerceport.CheckoutCountry
	expires time.Time
}

// Countries 返回指定语言下的国家选项清单，供页面构建器结算表单使用（结果按语言进程内有界缓存）。
func (s *Service) Countries(ctx context.Context, lang string) []commerceport.CheckoutCountry {
	if s == nil {
		return nil
	}
	key := normalizeCheckoutLang(lang)
	if v, ok := s.checkoutCountries.Load(key); ok {
		if entry, ok := v.(checkoutCountriesEntry); ok && time.Now().Before(entry.expires) {
			return entry.items
		}
	}
	rows, err := s.ListCountryOptions(ctx, key)
	if err != nil {
		logger.Scene("build").Error(err, "结算表单国家清单读取失败")
		return nil
	}
	out := make([]commerceport.CheckoutCountry, 0, len(rows))
	for _, r := range rows {
		code := strings.TrimSpace(r.Code)
		if code == "" {
			continue
		}
		label := strings.TrimSpace(r.Label)
		if label == "" {
			label = code
		}
		out = append(out, commerceport.CheckoutCountry{Code: code, Label: label})
	}
	s.checkoutCountries.Store(key, checkoutCountriesEntry{items: out, expires: time.Now().Add(countryLabelTTL)})
	return out
}

// InvalidateCountries 清空进程内结算国家选项缓存，供字典/配置更新后新编译读取最新清单。
func (s *Service) InvalidateCountries() {
	if s == nil {
		return
	}
	s.checkoutCountries.Clear()
}

func normalizeCheckoutLang(lang string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "zh") {
		return "zh"
	}
	return "en"
}

var _ i18n.ValueLoader = (*Service)(nil).LoadI18nRuntimeValues

// LoadI18nRuntimeValues 读取 i18n 与 trade 配置组构造运行期语言配置。
func (s *Service) LoadI18nRuntimeValues(ctx context.Context) (i18n.RuntimeValues, error) {
	if s == nil {
		return i18n.RuntimeValues{}, errors.New("sysconfig 服务未初始化")
	}
	return loadI18nRuntimeValuesFromReader(ctx, s)
}

func loadI18nRuntimeValuesFromReader(ctx context.Context, reader sysconfigcontract.ConfigReader) (i18n.RuntimeValues, error) {
	if reader == nil {
		return i18n.RuntimeValues{}, errors.New("sysconfig 配置读取口未注入")
	}
	group, err := reader.GetGroup(ctx, sysconfigcontract.GroupI18n)
	if err != nil {
		if errors.Is(err, sysconfigcontract.ErrGroupNotFound) {
			return i18n.RuntimeValues{}, nil
		}
		return i18n.RuntimeValues{}, err
	}
	if group == nil {
		return i18n.RuntimeValues{}, nil
	}
	values, problems := RuntimeValuesOf(group.Data)

	if trade, terr := reader.GetGroup(ctx, sysconfigcontract.GroupTrade); terr == nil && trade != nil {
		if v, ok := trade.Data["default_country"].(string); ok {
			values.DefaultCountry = strings.TrimSpace(v)
		}
		if v, ok := trade.Data["default_currency"].(string); ok {
			values.DefaultCurrency = strings.TrimSpace(v)
		}
	} else if terr != nil && !errors.Is(terr, sysconfigcontract.ErrGroupNotFound) {
		return i18n.RuntimeValues{}, terr
	}

	for _, p := range problems {
		logger.Scene("i18n").With("group", sysconfigcontract.GroupI18n).Warn(p)
	}
	return values, nil
}

// RuntimeValuesOf 从 sysconfig i18n 组字典解析并校验语言运行期参数。
func RuntimeValuesOf(data map[string]any) (vals i18n.RuntimeValues, problems []string) {
	vals.DefaultLang = i18nStringValueOf(data, sysconfigcontract.KeyDefaultLang, &problems)
	vals.SiteLangURLMode = i18nStringValueOf(data, sysconfigcontract.KeySiteLangURLMode, &problems)
	vals.LangURLCodes = i18nURLCodesValueOf(data, sysconfigcontract.KeyLangURLCodes, &problems)
	sort.Strings(problems)
	return vals, problems
}

func i18nStringValueOf(data map[string]any, key string, problems *[]string) string {
	raw, ok := data[key]
	if !ok || raw == nil {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		*problems = append(*problems, fmt.Sprintf("%s 取值类型不是字符串（%T），该键按未配置处理", key, raw))
		return ""
	}
	return strings.TrimSpace(s)
}

func i18nURLCodesValueOf(data map[string]any, key string, problems *[]string) map[string]string {
	raw, ok := data[key]
	if !ok || raw == nil {
		return nil
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		*problems = append(*problems, fmt.Sprintf("%s 取值类型不是对象（%T），该键按未配置处理", key, raw))
		return nil
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		code, ok := v.(string)
		if !ok || strings.TrimSpace(code) == "" {
			*problems = append(*problems, fmt.Sprintf("%s.%s 取值非法（%v），已忽略该项", key, k, v))
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(code)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
