package storage

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"wabiaozhu/analytics-service/models"
)

type MemoryStorage struct {
	mu    sync.RWMutex
	tasks map[string]*models.TaskRecord
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		tasks: make(map[string]*models.TaskRecord),
	}
}

func (m *MemoryStorage) SaveTask(ctx context.Context, record *models.TaskRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tasks[record.TaskID] = record
	return nil
}

func (m *MemoryStorage) GetTask(ctx context.Context, taskID string) (*models.TaskRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	record, ok := m.tasks[taskID]
	if !ok {
		return nil, fmt.Errorf("task not found: %s", taskID)
	}
	clone := *record
	return &clone, nil
}

func (m *MemoryStorage) ListTasks(ctx context.Context, taskType models.TaskType, status models.TaskStatus, offset, limit int) (*models.TaskListResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tasks := make([]*models.TaskRecord, 0, len(m.tasks))
	for _, t := range m.tasks {
		if taskType != "" && t.TaskType != taskType {
			continue
		}
		if status != "" && t.Status != status {
			continue
		}
		tasks = append(tasks, t)
	}

	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})

	total := len(tasks)
	if limit <= 0 {
		limit = 100
	}
	end := offset + limit
	if end > total {
		end = total
	}
	if offset > total {
		offset = total
		end = total
	}

	result := make([]models.TaskRecord, 0, end-offset)
	for i := offset; i < end; i++ {
		clone := *tasks[i]
		result = append(result, clone)
	}

	return &models.TaskListResponse{
		Total:  total,
		Offset: offset,
		Limit:  limit,
		Tasks:  result,
	}, nil
}

func (m *MemoryStorage) Close() error {
	return nil
}
