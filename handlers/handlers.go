package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"wabiaozhu/analytics-service/analytics"
	"wabiaozhu/analytics-service/models"
	"wabiaozhu/analytics-service/storage"
)

type Handler struct {
	store storage.Storage
}

func NewHandler(store storage.Storage) *Handler {
	return &Handler{store: store}
}

func generateTaskID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Response{Success: status < 400, Data: data})
}

func writeError(w http.ResponseWriter, status int, err string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Response{Success: false, Error: err})
}

func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "time": time.Now().String()})
}

type OutlierRequest struct {
	Data      []models.DataPoint  `json:"data"`
	Method    models.OutlierMethod `json:"method"`
	Threshold float64             `json:"threshold,omitempty"`
}

func (h *Handler) DetectOutliers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	start := time.Now()
	taskID := generateTaskID()

	var req OutlierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.saveFailedTask(ctx, taskID, models.TaskTypeOutlier, 0, start, err.Error())
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Data) == 0 {
		h.saveFailedTask(ctx, taskID, models.TaskTypeOutlier, 0, start, "empty data array")
		writeError(w, http.StatusBadRequest, "data array cannot be empty")
		return
	}

	method := req.Method
	if method == "" {
		method = models.MethodIQR
	}

	var result *models.OutlierResult
	var err error

	switch method {
	case models.MethodIQR:
		result, err = analytics.DetectOutliersIQR(req.Data, taskID)
	case models.MethodZScore:
		threshold := req.Threshold
		if threshold <= 0 {
			threshold = 3.0
		}
		result, err = analytics.DetectOutliersZScore(req.Data, taskID, threshold)
	default:
		h.saveFailedTask(ctx, taskID, models.TaskTypeOutlier, len(req.Data), start, "unsupported method: "+string(method))
		writeError(w, http.StatusBadRequest, "unsupported method, use 'iqr' or 'zscore'")
		return
	}

	if err != nil {
		h.saveFailedTask(ctx, taskID, models.TaskTypeOutlier, len(req.Data), start, err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	duration := time.Since(start).Milliseconds()
	resultMap := outlierResultToMap(result)

	taskRecord := &models.TaskRecord{
		TaskID:      taskID,
		TaskType:    models.TaskTypeOutlier,
		Status:      models.TaskStatusSuccess,
		CreatedAt:   start,
		CompletedAt: time.Now(),
		DurationMs:  duration,
		DataCount:   len(req.Data),
		Result:      resultMap,
	}

	if err := h.store.SaveTask(ctx, taskRecord); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save task: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

type DCARequest struct {
	Data   []models.DataPoint  `json:"data"`
	Config analytics.DCAConfig `json:"config,omitempty"`
}

func (h *Handler) ComputeDCA(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	start := time.Now()
	taskID := generateTaskID()

	var req DCARequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.saveFailedTask(ctx, taskID, models.TaskTypeDCA, 0, start, err.Error())
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if len(req.Data) == 0 {
		h.saveFailedTask(ctx, taskID, models.TaskTypeDCA, 0, start, "empty data array")
		writeError(w, http.StatusBadRequest, "data array cannot be empty")
		return
	}

	config := req.Config
	if config.InvestAmountPerPeriod <= 0 {
		config.InvestAmountPerPeriod = analytics.DefaultDCAConfig().InvestAmountPerPeriod
	}
	if config.InvestInterval == "" {
		config.InvestInterval = analytics.DefaultDCAConfig().InvestInterval
	}
	if config.RiskFreeRate <= 0 {
		config.RiskFreeRate = analytics.DefaultDCAConfig().RiskFreeRate
	}
	if config.AnnualizationFactor <= 0 {
		config.AnnualizationFactor = analytics.DefaultDCAConfig().AnnualizationFactor
	}

	result, err := analytics.ComputeDCAStrategy(req.Data, taskID, config)
	if err != nil {
		h.saveFailedTask(ctx, taskID, models.TaskTypeDCA, len(req.Data), start, err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	duration := time.Since(start).Milliseconds()
	resultMap := dcaResultToMap(result)

	taskRecord := &models.TaskRecord{
		TaskID:      taskID,
		TaskType:    models.TaskTypeDCA,
		Status:      models.TaskStatusSuccess,
		CreatedAt:   start,
		CompletedAt: time.Now(),
		DurationMs:  duration,
		DataCount:   len(req.Data),
		Result:      resultMap,
	}

	if err := h.store.SaveTask(ctx, taskRecord); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save task: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	taskID := r.PathValue("id")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "task id is required")
		return
	}

	task, err := h.store.GetTask(ctx, taskID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query := r.URL.Query()
	taskType := models.TaskType(query.Get("type"))
	status := models.TaskStatus(query.Get("status"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 500 {
		limit = 500
	}

	response, err := h.store.ListTasks(ctx, taskType, status, offset, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) saveFailedTask(ctx context.Context, taskID string, taskType models.TaskType, dataCount int, start time.Time, errMsg string) {
	taskRecord := &models.TaskRecord{
		TaskID:       taskID,
		TaskType:     taskType,
		Status:       models.TaskStatusFailed,
		CreatedAt:    start,
		CompletedAt:  time.Now(),
		DurationMs:   time.Since(start).Milliseconds(),
		DataCount:    dataCount,
		ErrorMessage: errMsg,
	}
	h.store.SaveTask(ctx, taskRecord)
}

func outlierResultToMap(r *models.OutlierResult) map[string]interface{} {
	byFieldSummary := make(map[string]interface{})
	for k, v := range r.ByField {
		summary := map[string]interface{}{
			"method":        v.Method,
			"lower_fence":   v.LowerFence,
			"upper_fence":   v.UpperFence,
			"valid_count":   v.ValidCount,
			"missing_count": v.MissingCount,
			"outlier_count": v.OutlierCount,
		}
		if v.Method == models.MethodIQR {
			summary["q1"] = v.Q1
			summary["q3"] = v.Q3
			summary["iqr"] = v.IQR
		}
		if v.Method == models.MethodZScore {
			summary["mean"] = v.Mean
			summary["std_dev"] = v.StdDev
			summary["threshold"] = v.Threshold
		}
		byFieldSummary[k] = summary
	}
	return map[string]interface{}{
		"task_id":        r.TaskID,
		"method":         r.Method,
		"timestamp":      r.Timestamp,
		"total_data":     r.TotalData,
		"by_field":       byFieldSummary,
		"outliers_count": len(r.Outliers),
	}
}

func dcaResultToMap(r *models.DCAResult) map[string]interface{} {
	return map[string]interface{}{
		"task_id":                  r.TaskID,
		"timestamp":                r.Timestamp,
		"total_data":               r.TotalData,
		"data_quality":             r.DataQuality,
		"invest_interval":          r.InvestInterval,
		"invest_amount_per_period": r.InvestAmountPerPeriod,
		"total_invested":           r.TotalInvested,
		"final_value":              r.FinalValue,
		"total_return":             r.TotalReturn,
		"total_return_rate":        r.TotalReturnRate,
		"sharpe_ratio":             r.SharpeRatio,
		"max_drawdown":             r.MaxDrawdown,
		"max_drawdown_start":       r.MaxDrawdownStart,
		"max_drawdown_end":         r.MaxDrawdownEnd,
		"investment_records_count": len(r.InvestmentRecords),
		"equity_curve_points":      len(r.EquityCurve),
		"price_filled_count":       r.PriceFilledCount,
	}
}
