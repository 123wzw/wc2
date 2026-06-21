package analytics

import (
	"math"
	"sort"
	"time"

	"wabiaozhu/analytics-service/models"
)

func quartile(sorted []float64, q float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	pos := float64(n-1) * q
	lower := int(pos)
	upper := lower + 1
	if upper >= n {
		return sorted[n-1]
	}
	frac := pos - float64(lower)
	return sorted[lower]*(1-frac) + sorted[upper]*frac
}

func ComputeIQR(values []float64) (q1, q3, iqr, lowerFence, upperFence float64) {
	if len(values) == 0 {
		return 0, 0, 0, 0, 0
	}
	sorted := make([]float64, len(values))
	copy(sorted, values)
	sort.Float64s(sorted)
	q1 = quartile(sorted, 0.25)
	q3 = quartile(sorted, 0.75)
	iqr = q3 - q1
	lowerFence = q1 - 1.5*iqr
	upperFence = q3 + 1.5*iqr
	return
}

func fieldValues(data []models.DataPoint, field models.OutlierField) ([]float64, int) {
	values := make([]float64, 0, len(data))
	missing := 0
	for _, d := range data {
		var v *float64
		switch field {
		case models.OutlierPrice:
			v = d.Price
		case models.OutlierVolume:
			v = d.Volume
		case models.OutlierTurnover:
			v = d.Turnover
		}
		if v != nil {
			values = append(values, *v)
		} else {
			missing++
		}
	}
	return values, missing
}

func computeMean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func computeStdDev(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	m := computeMean(values)
	sum := 0.0
	for _, v := range values {
		d := v - m
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(values)-1))
}

func DetectOutliersIQR(data []models.DataPoint, taskID string) (*models.OutlierResult, error) {
	return detectOutliers(data, taskID, models.MethodIQR, 0)
}

func DetectOutliersZScore(data []models.DataPoint, taskID string, threshold float64) (*models.OutlierResult, error) {
	return detectOutliers(data, taskID, models.MethodZScore, threshold)
}

func detectOutliers(data []models.DataPoint, taskID string, method models.OutlierMethod, threshold float64) (*models.OutlierResult, error) {
	result := &models.OutlierResult{
		TaskID:    taskID,
		Method:    method,
		Timestamp: time.Now(),
		TotalData: len(data),
		ByField:   make(map[string]models.OutlierStats),
		Outliers:  []models.OutlierItem{},
	}

	if len(data) == 0 {
		return result, nil
	}

	fields := []models.OutlierField{
		models.OutlierPrice,
		models.OutlierVolume,
		models.OutlierTurnover,
	}

	for _, field := range fields {
		values, missingCount := fieldValues(data, field)
		validCount := len(values)

		if validCount == 0 {
			result.ByField[string(field)] = models.OutlierStats{
				Method:       method,
				ValidCount:   0,
				MissingCount: missingCount,
			}
			continue
		}

		var stats models.OutlierStats
		switch method {
		case models.MethodIQR:
			stats = detectIQRField(data, field, values, validCount, missingCount)
		case models.MethodZScore:
			stats = detectZScoreField(data, field, values, threshold, validCount, missingCount)
		}

		for i, d := range data {
			var v *float64
			switch field {
			case models.OutlierPrice:
				v = d.Price
			case models.OutlierVolume:
				v = d.Volume
			case models.OutlierTurnover:
				v = d.Turnover
			}
			if v == nil {
				continue
			}

			val := *v
			var isOutlier bool
			var score float64

			switch method {
			case models.MethodIQR:
				isOutlier = val < stats.LowerFence || val > stats.UpperFence
			case models.MethodZScore:
				if stats.StdDev > 0 {
					score = math.Abs(val-stats.Mean) / stats.StdDev
					isOutlier = score > stats.Threshold
				}
			}

			if isOutlier {
				item := models.OutlierItem{
					Index:      i,
					Timestamp:  d.Timestamp,
					Field:      field,
					Value:      val,
					LowerBound: stats.LowerFence,
					UpperBound: stats.UpperFence,
				}
				if method == models.MethodZScore {
					item.Score = score
				}
				result.Outliers = append(result.Outliers, item)
				stats.OutlierCount++
			}
		}

		result.ByField[string(field)] = stats
	}

	return result, nil
}

func detectIQRField(data []models.DataPoint, field models.OutlierField, values []float64, validCount, missingCount int) models.OutlierStats {
	q1, q3, iqr, lf, uf := ComputeIQR(values)
	return models.OutlierStats{
		Method:       models.MethodIQR,
		Q1:           q1,
		Q3:           q3,
		IQR:          iqr,
		LowerFence:   lf,
		UpperFence:   uf,
		ValidCount:   validCount,
		MissingCount: missingCount,
	}
}

func detectZScoreField(data []models.DataPoint, field models.OutlierField, values []float64, threshold float64, validCount, missingCount int) models.OutlierStats {
	if threshold <= 0 {
		threshold = 3.0
	}

	m := computeMean(values)
	sd := computeStdDev(values)

	var lf, uf float64
	if sd > 0 {
		lf = m - threshold*sd
		uf = m + threshold*sd
	}

	return models.OutlierStats{
		Method:       models.MethodZScore,
		Mean:         m,
		StdDev:       sd,
		Threshold:    threshold,
		LowerFence:   lf,
		UpperFence:   uf,
		ValidCount:   validCount,
		MissingCount: missingCount,
	}
}
