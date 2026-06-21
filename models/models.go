package models

import "time"

type DataPoint struct {
	Timestamp int64    `json:"timestamp"`
	Price     *float64 `json:"price"`
	Volume    *float64 `json:"volume"`
	Turnover  *float64 `json:"turnover"`
}

type OutlierField string

const (
	OutlierPrice    OutlierField = "price"
	OutlierVolume   OutlierField = "volume"
	OutlierTurnover OutlierField = "turnover"
)

type OutlierMethod string

const (
	MethodIQR    OutlierMethod = "iqr"
	MethodZScore OutlierMethod = "zscore"
)

type OutlierItem struct {
	Index      int          `json:"index"`
	Timestamp  int64        `json:"timestamp"`
	Field      OutlierField `json:"field"`
	Value      float64      `json:"value"`
	LowerBound float64      `json:"lower_bound"`
	UpperBound float64      `json:"upper_bound"`
	Score      float64      `json:"score,omitempty"`
}

type OutlierStats struct {
	Method       OutlierMethod `json:"method"`
	Q1           float64       `json:"q1,omitempty"`
	Q3           float64       `json:"q3,omitempty"`
	IQR          float64       `json:"iqr,omitempty"`
	LowerFence   float64       `json:"lower_fence"`
	UpperFence   float64       `json:"upper_fence"`
	Mean         float64       `json:"mean,omitempty"`
	StdDev       float64       `json:"std_dev,omitempty"`
	Threshold    float64       `json:"threshold,omitempty"`
	ValidCount   int           `json:"valid_count"`
	MissingCount int           `json:"missing_count"`
	OutlierCount int           `json:"outlier_count"`
}

type OutlierResult struct {
	TaskID    string                  `json:"task_id"`
	Method    OutlierMethod           `json:"method"`
	Timestamp time.Time               `json:"timestamp"`
	TotalData int                     `json:"total_data"`
	ByField   map[string]OutlierStats `json:"by_field"`
	Outliers  []OutlierItem           `json:"outliers"`
}

type DataQuality struct {
	TotalRecords       int            `json:"total_records"`
	ValidRecords       int            `json:"valid_records"`
	RecordsWithMissing int            `json:"records_with_missing"`
	MissingByField     map[string]int `json:"missing_by_field"`
}

type DCAInvestmentRecord struct {
	InvestDate       int64   `json:"invest_date"`
	InvestPrice      float64 `json:"invest_price"`
	Shares           float64 `json:"shares"`
	CumulativeShares float64 `json:"cumulative_shares"`
	CumulativeCost   float64 `json:"cumulative_cost"`
}

type DCAResult struct {
	TaskID                string                  `json:"task_id"`
	Timestamp             time.Time               `json:"timestamp"`
	TotalData             int                     `json:"total_data"`
	DataQuality           DataQuality             `json:"data_quality"`
	InvestInterval        string                  `json:"invest_interval"`
	InvestAmountPerPeriod float64                 `json:"invest_amount_per_period"`
	TotalInvested         float64                 `json:"total_invested"`
	FinalValue            float64                 `json:"final_value"`
	TotalReturn           float64                 `json:"total_return"`
	TotalReturnRate       float64                 `json:"total_return_rate"`
	SharpeRatio           float64                 `json:"sharpe_ratio"`
	MaxDrawdown           float64                 `json:"max_drawdown"`
	MaxDrawdownStart      int64                   `json:"max_drawdown_start"`
	MaxDrawdownEnd        int64                   `json:"max_drawdown_end"`
	InvestmentRecords     []DCAInvestmentRecord   `json:"investment_records"`
	EquityCurve           []EquityPoint           `json:"equity_curve"`
	PriceFilledCount      int                     `json:"price_filled_count"`
}

type EquityPoint struct {
	Timestamp    int64   `json:"timestamp"`
	Value        float64 `json:"value"`
	Cost         float64 `json:"cost"`
	Drawdown     float64 `json:"drawdown"`
	PriceMissing bool    `json:"price_missing,omitempty"`
}

type TaskStatus string

const (
	TaskStatusSuccess TaskStatus = "success"
	TaskStatusFailed  TaskStatus = "failed"
)

type TaskType string

const (
	TaskTypeOutlier TaskType = "outlier_detection"
	TaskTypeDCA     TaskType = "dca_strategy"
)

type TaskRecord struct {
	TaskID       string                 `json:"task_id"`
	TaskType     TaskType               `json:"task_type"`
	Status       TaskStatus             `json:"status"`
	CreatedAt    time.Time              `json:"created_at"`
	CompletedAt  time.Time              `json:"completed_at"`
	DurationMs   int64                  `json:"duration_ms"`
	DataCount    int                    `json:"data_count"`
	Result       map[string]interface{} `json:"result,omitempty"`
	ErrorMessage string                 `json:"error_message,omitempty"`
}

type TaskListResponse struct {
	Total  int          `json:"total"`
	Offset int          `json:"offset"`
	Limit  int          `json:"limit"`
	Tasks  []TaskRecord `json:"tasks"`
}
