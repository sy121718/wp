package outbound

import (
	"errors"
	"strconv"
	"strings"
)

// KnownCurrency 识别驱动统一换算支持的 ISO 币种。
func KnownCurrency(currency string) bool {
	const codes = " AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BRL BSD BTN BWP BYN BZD CAD CDF CHF CLP CNY COP CRC CUP CVE CZK DJF DKK DOP DZD EGP ETB EUR FJD FKP GBP GEL GHS GIP GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES KGS KHR KMF KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MYR MZN NAD NGN NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD TZS UAH UGX USD UYU UZS VES VND VUV WST XAF XCD XOF XPF YER ZAR ZMW ZWL "
	return len(currency) == 3 && strings.Contains(codes, " "+strings.ToUpper(currency)+" ")
}

// Exponent 返回结账协议使用的货币小数位数。
func Exponent(currency string) int {
	switch strings.ToUpper(currency) {
	case "JPY", "KRW", "VND", "IDR", "HUF", "CLP", "BIF", "DJF", "GNF", "KMF", "PYG", "RWF", "UGX", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

// FormatDecimal 无损地把最小单位转为网关金额字符串。
func FormatDecimal(amountMinor int64, currency string) string {
	exponent := Exponent(currency)
	digits := strconv.FormatInt(amountMinor, 10)
	if exponent == 0 {
		return digits
	}
	unsigned, negative := strings.CutPrefix(digits, "-")
	unsigned = strings.Repeat("0", max(0, exponent+1-len(unsigned))) + unsigned
	split := len(unsigned) - exponent
	if negative {
		return "-" + unsigned[:split] + "." + unsigned[split:]
	}
	return unsigned[:split] + "." + unsigned[split:]
}

// ParseToMinor 解析十进制数，拒绝舍入、科学计数与整数溢出。
func ParseToMinor(decimal, currency string) (int64, error) {
	digits, negative := strings.CutPrefix(strings.TrimSpace(decimal), "-")
	whole, fraction, point := strings.Cut(digits, ".")
	precision := Exponent(currency)
	if whole == "" || (point && fraction == "") || len(fraction) > precision || strings.ContainsFunc(whole+fraction, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, errors.New("无效的货币金额")
	}
	digits = whole + fraction + strings.Repeat("0", precision-len(fraction))
	if negative {
		digits = "-" + digits
	}
	return strconv.ParseInt(digits, 10, 64)
}
