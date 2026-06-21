package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	influxdb2 "github.com/influxdata/influxdb-client-go/v2"
	"github.com/influxdata/influxdb-client-go/v2/api"

	"wabiaozhu/analytics-service/models"
)

const (
	bucketTasks     = "analytics_tasks"
	measurementTask = "task"
)

type InfluxDBStorage struct {
	client   influxdb2.Client
	writeAPI api.WriteAPIBlocking
	queryAPI api.QueryAPI
	bucket   string
	org      string
}

type InfluxDBConfig struct {
	URL    string
	Token  string
	Org    string
	Bucket string
}

func NewInfluxDBStorage(config InfluxDBConfig) (*InfluxDBStorage, error) {
	if config.Bucket == "" {
		config.Bucket = bucketTasks
	}

	client := influxdb2.NewClient(config.URL, config.Token)
	writeAPI := client.WriteAPIBlocking(config.Org, config.Bucket)
	queryAPI := client.QueryAPI(config.Org)

	return &InfluxDBStorage{
		client:   client,
		writeAPI: writeAPI,
		queryAPI: queryAPI,
		bucket:   config.Bucket,
		org:      config.Org,
	}, nil
}

func (s *InfluxDBStorage) SaveTask(ctx context.Context, record *models.TaskRecord) error {
	resultJSON, err := json.Marshal(record.Result)
	if err != nil {
		resultJSON = []byte("{}")
	}

	p := influxdb2.NewPointWithMeasurement(measurementTask).
		AddTag("task_id", record.TaskID).
		AddTag("task_type", string(record.TaskType)).
		AddTag("status", string(record.Status)).
		AddField("data_count", int64(record.DataCount)).
		AddField("duration_ms", record.DurationMs).
		AddField("error_message", record.ErrorMessage).
		AddField("result_json", string(resultJSON)).
		SetTime(record.CreatedAt)

	if err := s.writeAPI.WritePoint(ctx, p); err != nil {
		return fmt.Errorf("failed to write task point: %w", err)
	}
	return nil
}

func (s *InfluxDBStorage) GetTask(ctx context.Context, taskID string) (*models.TaskRecord, error) {
	query := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: 0, stop: now())
			|> filter(fn: (r) => r._measurement == "task" and r.task_id == "%s")
			|> pivot(rowKey:["_time"], columnKey: ["_field"], valueColumn: "_value")
			|> sort(columns: ["_time"], desc: true)
			|> limit(n: 1)
	`, s.bucket, taskID)

	result, err := s.queryAPI.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query task: %w", err)
	}
	defer result.Close()

	if result.Next() {
		return recordFromRow(result.Record().Values()), nil
	}
	if result.Err() != nil {
		return nil, fmt.Errorf("query iteration error: %w", result.Err())
	}
	return nil, fmt.Errorf("task not found: %s", taskID)
}

func (s *InfluxDBStorage) ListTasks(ctx context.Context, taskType models.TaskType, status models.TaskStatus, offset, limit int) (*models.TaskListResponse, error) {
	filterParts := []string{`r._measurement == "task"`}
	if taskType != "" {
		filterParts = append(filterParts, fmt.Sprintf(`r.task_type == "%s"`, taskType))
	}
	if status != "" {
		filterParts = append(filterParts, fmt.Sprintf(`r.status == "%s"`, status))
	}
	filter := joinFilters(filterParts)

	total, err := s.countTasks(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to count tasks: %w", err)
	}

	if total == 0 {
		return &models.TaskListResponse{
			Total:  0,
			Offset: offset,
			Limit:  limit,
			Tasks:  []models.TaskRecord{},
		}, nil
	}

	listQuery := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: 0, stop: now())
			|> filter(fn: (r) => %s)
			|> pivot(rowKey:["_time"], columnKey: ["_field"], valueColumn: "_value")
			|> sort(columns: ["_time"], desc: true)
			|> limit(n: %d, offset: %d)
	`, s.bucket, filter, limit, offset)

	listResult, err := s.queryAPI.Query(ctx, listQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to list tasks: %w", err)
	}
	defer listResult.Close()

	tasks := make([]models.TaskRecord, 0, limit)
	for listResult.Next() {
		tasks = append(tasks, *recordFromRow(listResult.Record().Values()))
	}
	if listResult.Err() != nil {
		return nil, fmt.Errorf("list query iteration error: %w", listResult.Err())
	}

	return &models.TaskListResponse{
		Total:  total,
		Offset: offset,
		Limit:  limit,
		Tasks:  tasks,
	}, nil
}

func (s *InfluxDBStorage) countTasks(ctx context.Context, filter string) (int, error) {
	countQuery := fmt.Sprintf(`
		from(bucket: "%s")
			|> range(start: 0, stop: now())
			|> filter(fn: (r) => %s)
			|> keyValues(keyColumns: ["task_id"])
			|> group()
			|> distinct(column: "task_id")
			|> count()
	`, s.bucket, filter)

	result, err := s.queryAPI.Query(ctx, countQuery)
	if err != nil {
		return 0, err
	}
	defer result.Close()

	if result.Next() {
		if v, ok := result.Record().ValueByKey("_value").(int64); ok {
			return int(v), nil
		}
	}
	if result.Err() != nil {
		return 0, result.Err()
	}

	return 0, nil
}

func (s *InfluxDBStorage) Close() error {
	s.client.Close()
	return nil
}

func joinFilters(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	result := parts[0]
	for i := 1; i < len(parts); i++ {
		result += " and " + parts[i]
	}
	return result
}

func recordFromRow(row map[string]interface{}) *models.TaskRecord {
	record := &models.TaskRecord{
		Result: make(map[string]interface{}),
	}

	if v, ok := row["task_id"].(string); ok {
		record.TaskID = v
	}
	if v, ok := row["task_type"].(string); ok {
		record.TaskType = models.TaskType(v)
	}
	if v, ok := row["status"].(string); ok {
		record.Status = models.TaskStatus(v)
	}
	if t, ok := row["_time"].(time.Time); ok {
		record.CreatedAt = t
		record.CompletedAt = t
	}
	if v, ok := row["data_count"].(int64); ok {
		record.DataCount = int(v)
	}
	if v, ok := row["duration_ms"].(int64); ok {
		record.DurationMs = v
	}
	if v, ok := row["error_message"].(string); ok {
		record.ErrorMessage = v
	}
	if v, ok := row["result_json"].(string); ok {
		var resultMap map[string]interface{}
		if err := json.Unmarshal([]byte(v), &resultMap); err == nil {
			record.Result = resultMap
		}
	}

	return record
}
