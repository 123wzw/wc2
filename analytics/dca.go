package analytics

import (
	"math"
	"sort"
	"time"

	"wabiaozhu/analytics-service/models"
)

type DCAConfig struct {
	InvestInterval        string  `json:"invest_interval"`
	InvestAmountPerPeriod float64 `json:"invest_amount_per_period"`
	RiskFreeRate          float64 `json:"risk_free_rate"`
	AnnualizationFactor   float64 `json:"annualization_factor"`
}

func DefaultDCAConfig() DCAConfig {
	return DCAConfig{
		InvestInterval:        "daily",
		InvestAmountPerPeriod: 1000.0,
		RiskFreeRate:          0.03,
		AnnualizationFactor:   252.0,
	}
}

func sortByTimestamp(data []models.DataPoint) {
	sort.Slice(data, func(i, j int) bool {
		return data[i].Timestamp < data[j].Timestamp
	})
}

func shouldInvest(ts int64, lastTs int64, interval string) bool {
	if lastTs == 0 {
		return true
	}
	t := time.Unix(ts, 0)
	lt := time.Unix(lastTs, 0)

	switch interval {
	case "daily":
		return !sameDay(t, lt)
	case "weekly":
		ty, tw := t.ISOWeek()
		ly, lw := lt.ISOWeek()
		return ty != ly || tw != lw
	case "monthly":
		return t.Year() != lt.Year() || t.Month() != lt.Month()
	default:
		return !sameDay(t, lt)
	}
}

func sameDay(t1, t2 time.Time) bool {
	return t1.Year() == t2.Year() && t1.YearDay() == t2.YearDay()
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func stddev(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	m := mean(values)
	sum := 0.0
	for _, v := range values {
		d := v - m
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(values)-1))
}

func ComputeSharpeRatio(returns []float64, riskFreeRate float64, annualFactor float64) float64 {
	if len(returns) < 2 {
		return 0
	}
	rfPerPeriod := riskFreeRate / annualFactor
	excess := make([]float64, len(returns))
	for i, r := range returns {
		excess[i] = r - rfPerPeriod
	}
	m := mean(excess)
	s := stddev(excess)
	if s == 0 {
		return 0
	}
	return (m / s) * math.Sqrt(annualFactor)
}

func forwardFillPrices(data []models.DataPoint) ([]float64, []bool, int) {
	n := len(data)
	prices := make([]float64, n)
	missing := make([]bool, n)
	filled := 0

	var lastPrice float64
	hasLast := false

	for i := 0; i < n; i++ {
		if data[i].Price != nil {
			prices[i] = *data[i].Price
			missing[i] = false
			lastPrice = *data[i].Price
			hasLast = true
		} else {
			missing[i] = true
			if hasLast {
				prices[i] = lastPrice
				filled++
			}
		}
	}

	if !hasLast {
		return prices, missing, filled
	}

	var firstPrice float64
	firstIdx := -1
	for i := 0; i < n; i++ {
		if data[i].Price != nil {
			firstPrice = *data[i].Price
			firstIdx = i
			break
		}
	}

	for i := 0; i < firstIdx; i++ {
		prices[i] = firstPrice
		filled++
	}

	return prices, missing, filled
}

func assessDataQuality(data []models.DataPoint) models.DataQuality {
	dq := models.DataQuality{
		TotalRecords:   len(data),
		ValidRecords:   0,
		MissingByField: make(map[string]int),
	}

	missingPrice := 0
	missingVolume := 0
	missingTurnover := 0

	for _, d := range data {
		hasAll := true
		if d.Price == nil {
			missingPrice++
			hasAll = false
		}
		if d.Volume == nil {
			missingVolume++
			hasAll = false
		}
		if d.Turnover == nil {
			missingTurnover++
			hasAll = false
		}
		if hasAll {
			dq.ValidRecords++
		}
	}

	dq.RecordsWithMissing = dq.TotalRecords - dq.ValidRecords
	dq.MissingByField["price"] = missingPrice
	dq.MissingByField["volume"] = missingVolume
	dq.MissingByField["turnover"] = missingTurnover

	return dq
}

func ComputeDCAStrategy(data []models.DataPoint, taskID string, config DCAConfig) (*models.DCAResult, error) {
	result := &models.DCAResult{
		TaskID:                taskID,
		Timestamp:             time.Now(),
		TotalData:             len(data),
		InvestInterval:        config.InvestInterval,
		InvestAmountPerPeriod: config.InvestAmountPerPeriod,
		InvestmentRecords:     []models.DCAInvestmentRecord{},
		EquityCurve:           []models.EquityPoint{},
		DataQuality:           assessDataQuality(data),
	}

	if len(data) == 0 {
		return result, nil
	}

	sortedData := make([]models.DataPoint, len(data))
	copy(sortedData, data)
	sortByTimestamp(sortedData)

	prices, priceMissing, priceFilled := forwardFillPrices(sortedData)
	result.PriceFilledCount = priceFilled

	if result.DataQuality.MissingByField["price"] == len(data) {
		return result, nil
	}

	var (
		totalInvested    float64
		cumulativeShares float64
		lastInvestTs     int64
	)

	values := make([]float64, len(sortedData))
	costs := make([]float64, len(sortedData))
	returns := make([]float64, 0)
	var prevValue float64

	for i, d := range sortedData {
		canInvest := d.Price != nil && *d.Price > 0
		if canInvest && shouldInvest(d.Timestamp, lastInvestTs, config.InvestInterval) {
			shares := config.InvestAmountPerPeriod / *d.Price
			cumulativeShares += shares
			totalInvested += config.InvestAmountPerPeriod
			result.InvestmentRecords = append(result.InvestmentRecords, models.DCAInvestmentRecord{
				InvestDate:       d.Timestamp,
				InvestPrice:      *d.Price,
				Shares:           shares,
				CumulativeShares: cumulativeShares,
				CumulativeCost:   totalInvested,
			})
			lastInvestTs = d.Timestamp
		}

		currentValue := cumulativeShares * prices[i]
		values[i] = currentValue
		costs[i] = totalInvested

		if i > 0 && prevValue > 0 {
			returns = append(returns, (currentValue-prevValue)/prevValue)
		}
		prevValue = currentValue
	}

	maxDD := 0.0
	var peakValue float64
	var peakIdx int
	var maxDDStartIdx, maxDDEndIdx int
	drawdowns := make([]float64, len(sortedData))

	for i := 0; i < len(sortedData); i++ {
		if values[i] > peakValue {
			peakValue = values[i]
			peakIdx = i
		}
		var dd float64
		if peakValue > 0 {
			dd = (peakValue - values[i]) / peakValue
		}
		drawdowns[i] = dd
		if dd > maxDD {
			maxDD = dd
			maxDDStartIdx = peakIdx
			maxDDEndIdx = i
		}
	}

	for i, d := range sortedData {
		result.EquityCurve = append(result.EquityCurve, models.EquityPoint{
			Timestamp:    d.Timestamp,
			Value:        values[i],
			Cost:         costs[i],
			Drawdown:     drawdowns[i],
			PriceMissing: priceMissing[i],
		})
	}

	finalValue := values[len(values)-1]
	totalReturn := finalValue - totalInvested
	totalReturnRate := 0.0
	if totalInvested > 0 {
		totalReturnRate = totalReturn / totalInvested
	}

	sharpe := ComputeSharpeRatio(returns, config.RiskFreeRate, config.AnnualizationFactor)

	result.TotalInvested = totalInvested
	result.FinalValue = finalValue
	result.TotalReturn = totalReturn
	result.TotalReturnRate = totalReturnRate
	result.SharpeRatio = sharpe
	result.MaxDrawdown = maxDD
	if maxDDStartIdx < len(sortedData) {
		result.MaxDrawdownStart = sortedData[maxDDStartIdx].Timestamp
	}
	if maxDDEndIdx < len(sortedData) {
		result.MaxDrawdownEnd = sortedData[maxDDEndIdx].Timestamp
	}

	return result, nil
}
