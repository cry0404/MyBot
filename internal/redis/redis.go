package redis

import (
	"context"
	"errors"
	"fmt"
	"log"
	"me/config"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewRedis(ctx context.Context, cfg *config.Config) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:          cfg.Redis.Addr,
		Username:      "default",
		Password:      cfg.Redis.Password,
		DB:            cfg.Redis.DB,
		Protocol:      2,
		UnstableResp3: true,
	})
	err := checkIndex(ctx, client, cfg.RAG.IndexName, cfg.RAG.KeyPrefix, cfg.RAG.Embedder.Dimension)

	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, fmt.Errorf("operation timeout, check redis running status: %w", err)
		}
	}
	return client, nil
}

// IndexExists 检查索引是否存在且包含数据
func IndexExists(ctx context.Context, client *redis.Client, indexName string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := client.Do(ctx, "FT.INFO", indexName).Result()
	if err != nil {
		return false
	}


	if info, ok := result.([]interface{}); ok {
		for i := 0; i < len(info)-1; i++ {
			if key, ok := info[i].(string); ok && key == "num_docs" {
				switch v := info[i+1].(type) {
				case string:
					return v != "0"
				case int64:
					return v != 0
				case int:
					return v != 0
				}
			}
		}
	}

	return false
}

func checkIndex(ctx context.Context, client *redis.Client, indexName, keyPrefix string, dim int) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := client.Do(ctx, "FT.INFO", indexName).Result()

	if err == nil {
		fmt.Printf(":%s index exist\n", indexName)
		return nil
	}

	err = client.Do(ctx,
		"FT.CREATE", indexName, // 创建名为 indexName 的索引
		"ON", "HASH", // 索引 Hash 类型的数据
		"PREFIX", "1", keyPrefix, // 监听以 keyPrefix 开头的所有键
		"SCHEMA",          // 定义字段结构
		"content", "TEXT", // content 字段是文本，可全文搜索
		"vector_content", "VECTOR", "HNSW", "6", // vector_content 是向量字段
		"TYPE", "FLOAT32", // 向量元素类型
		"DIM", fmt.Sprintf("%d", dim), // 向量维度
		"DISTANCE_METRIC", "COSINE", // 距离度量方式（余弦相似度）
	).Err()

	if err != nil {
		return fmt.Errorf("create index failed: %w", err)
	}

	log.Printf("index create successful!") //提示
	return nil

}
