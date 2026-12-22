package operation_setting

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	MMseqsDailyFreeOption          = "service_price_setting.mmseqs_daily_free_queries"
	MMseqsFastExpressionOption     = "service_price_setting.mmseqs_fast_expression"
	MMseqsStandardExpressionOption = "service_price_setting.mmseqs_standard_expression"
	MMseqsDeepExpressionOption     = "service_price_setting.mmseqs_deep_expression"
	MMseqsServicePriceOption       = "service_price_setting.mmseqs_per_100_characters"
	MMseqsFastPriceOption          = "service_price_setting.mmseqs_fast_per_100_characters"
	MMseqsDeepPriceOption          = "service_price_setting.mmseqs_deep_per_100_characters"
)

var servicePriceSetting struct {
	MMseqsDailyFreeQueries     int     `json:"mmseqs_daily_free_queries"`
	MMseqsFastExpression       string  `json:"mmseqs_fast_expression"`
	MMseqsStandardExpression   string  `json:"mmseqs_standard_expression"`
	MMseqsDeepExpression       string  `json:"mmseqs_deep_expression"`
	MMseqsPer100Characters     float64 `json:"mmseqs_per_100_characters"`
	MMseqsFastPer100Characters float64 `json:"mmseqs_fast_per_100_characters"`
	MMseqsDeepPer100Characters float64 `json:"mmseqs_deep_per_100_characters"`
}

func MMseqsDailyFreeQueries() int {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	limit, _ := strconv.Atoi(common.OptionMap[MMseqsDailyFreeOption])
	return limit
}

func MMseqsPriceExpression(tier string) string {
	key := MMseqsStandardExpressionOption
	switch tier {
	case "fast":
		key = MMseqsFastExpressionOption
	case "deep":
		key = MMseqsDeepExpressionOption
	}
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[key])
}

func init() {
	config.GlobalConfig.Register("service_price_setting", &servicePriceSetting)
}

func MMseqsPricePer100Characters(tier string) (float64, error) {
	key := MMseqsServicePriceOption
	switch tier {
	case "fast":
		key = MMseqsFastPriceOption
	case "deep":
		key = MMseqsDeepPriceOption
	}
	common.OptionMapRWMutex.RLock()
	value := common.OptionMap[key]
	common.OptionMapRWMutex.RUnlock()
	if value == "" {
		return 0, nil
	}
	return strconv.ParseFloat(value, 64)
}
