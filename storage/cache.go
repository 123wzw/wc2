package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"wabiaozhu/analytics-service/models"
)

const (
	taskCachePrefix   = "task:"
	taskListCacheKey  = "task_list:"
	taskCacheTTL      = 30 * time.Minute
	taskListCacheTTL  = 5 * time.Minute
)

type CacheStorage struct {
	inner Storage
	rdb   *redis.Client
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

func NewCacheStorage(inner Storage, redisCfg RedisConfig) (*CacheStorage, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     redisCfg.Addr,
		Password: redisCfg.Password,
		DB:       redisCfg.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		rdb.Close()
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &CacheStorage{
		inner: inner,
		rdb:   rdb,
	}, nil
}

func (cs *CacheStorage) SaveTask(ctx context.Context, record *models.TaskRecord) error {
	if err := cs.inner.SaveTask(ctx, record); err != nil {
		return err
	}

	cs.cacheTask(ctx, record)
	cs.invalidateListCache(ctx)

	return nil
}

func (cs *CacheStorage) GetTask(ctx context.Context, taskID string) (*models.TaskRecord, error) {
	cached, err := cs.getTaskFromCache(ctx, taskID)
	if err == nil && cached != nil {
		return cached, nil
	}

	record, err := cs.inner.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}

	cs.cacheTask(ctx, record)

	return record, nil
}

func (cs *CacheStorage) ListTasks(ctx context.Context, taskType models.TaskType, status models.TaskStatus, offset, limit int) (*models.TaskListResponse, error) {
	cacheKey := taskListCacheKey + buildListKeySuffix(taskType, status, offset, limit)

	cached, err := cs.getListFromCache(ctx, cacheKey)
	if err == nil && cached != nil {
		return cached, nil
	}

	response, err := cs.inner.ListTasks(ctx, taskType, status, offset, limit)
	if err != nil {
		return nil, err
	}

	cs.cacheList(ctx, cacheKey, response)

	return response, nil
}

func (cs *CacheStorage) Close() error {
	cs.rdb.Close()
	return cs.inner.Close()
}

func (cs *CacheStorage) cacheTask(ctx context.Context, record *models.TaskRecord) {
	data, err := json.Marshal(record)
	if err != nil {
		return
	}
	cs.rdb.Set(ctx, taskCachePrefix+record.TaskID, data, taskCacheTTL)
}

func (cs *CacheStorage) getTaskFromCache(ctx context.Context, taskID string) (*models.TaskRecord, error) {
	data, err := cs.rdb.Get(ctx, taskCachePrefix+taskID).Bytes()
	if err != nil {
		return nil, err
	}

	var record models.TaskRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}

	return &record, nil
}

func (cs *CacheStorage) cacheList(ctx context.Context, key string, response *models.TaskListResponse) {
	data, err := json.Marshal(response)
	if err != nil {
		return
	}
	cs.rdb.Set(ctx, key, data, taskListCacheTTL)
}

func (cs *CacheStorage) getListFromCache(ctx context.Context, key string) (*models.TaskListResponse, error) {
	data, err := cs.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}

	var response models.TaskListResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}

	return &response, nil
}

func (cs *CacheStorage) invalidateListCache(ctx context.Context) {
	iter := cs.rdb.Scan(ctx, 0, taskListCacheKey+"*", 100).Iterator()
	for iter.Next(ctx) {
		cs.rdb.Del(ctx, iter.Val())
	}
}

func buildListKeySuffix(taskType models.TaskType, status models.TaskStatus, offset, limit int) string {
	return fmt.Sprintf("%s:%s:%d:%d", taskType, status, offset, limit)
}
