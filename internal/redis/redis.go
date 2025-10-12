package redis

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewRedis(ctx context.Context, indexName, keyPrefix string, dim int) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:          "localhost:6379",
		Username:      "default",
		Password:      "123456",
		Protocol:      2,
		UnstableResp3: true,
	})
	err := checkIndex(ctx, client, indexName, keyPrefix, dim)

	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, fmt.Errorf("operation timeout, check redis running status: %w", err)
		}
	}
	return client, nil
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
