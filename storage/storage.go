package storage

import (
	"context"

	"wabiaozhu/analytics-service/models"
)

type Storage interface {
	SaveTask(ctx context.Context, record *models.TaskRecord) error
	GetTask(ctx context.Context, taskID string) (*models.TaskRecord, error)
	ListTasks(ctx context.Context, taskType models.TaskType, status models.TaskStatus, offset, limit int) (*models.TaskListResponse, error)
	Close() error
}
