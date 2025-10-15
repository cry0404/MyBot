package main

import (
	"context"
	"fmt"
	"log"
	"me/config"
	"me/internal/bot"
	"me/internal/bot/platforms/qq"
	"me/internal/rag"
	"me/internal/redis"
	"os"
	"os/signal"
	"syscall"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	ri "github.com/redis/go-redis/v9"
)

// 创建的实例要一一收回， 考虑长期记忆存储功能
func main() {
	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal("failed to load config: ", err)
	}

	ctx := context.Background()
	redisClient, qqAdapter, ragGraph, err := initInfrastructure(ctx, cfg)
	if err != nil {
		log.Fatal("falied to initialize services: ", err)
	}

	bot := bot.NewBot(cfg, ragGraph, qqAdapter)

	bot.Start()
	signalChan := make(chan os.Signal, 1)

	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM)
	<-signalChan
	stop(bot, redisClient)
}

func initInfrastructure(ctx context.Context, cfg *config.Config) (*ri.Client, *qq.QQAdapter, compose.Runnable[map[string]any, *schema.Message], error) {

	redisClient, err := redis.NewRedis(ctx, cfg)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create redis failed: %w", err)
	}

	embedder := rag.NewEmbedder(ctx, cfg.RAG.Embedder)
	splitter := rag.NewSplitter(ctx)
	indexer := rag.Newindexer(redisClient, embedder)

	// 判断索引是否已经建立
	isFirstLoad := !redis.IndexExists(ctx, redisClient, cfg.RAG.IndexName)

	if isFirstLoad {
		fmt.Println("Index structure exists but no data found, building index...")
		err = rag.IndexStore2Redis(splitter, indexer, cfg.RAG.DocsDir)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("failed to create index in redis: %w", err)
		}
		fmt.Println("Index built successfully!")
	} else {
		fmt.Println("Index already exists with data, skipping index building...")
	}

	// 提前创建 QQAdapter，用于创建 RAG Graph 中的 Tool
	var qqAdapter *qq.QQAdapter
	if cfg.Bot.QQ.Enabled {
		qqAdapter = qq.NewQQAdapter(cfg.Bot.QQ.NapCatWSURL, cfg.Bot.QQ.AccessToken)
	}

	ragGraph, err := createRAGGraph(ctx, cfg, qqAdapter)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to create RAG graph: %w", err)
	}

	return redisClient, qqAdapter, ragGraph, nil
}

func stop(bot *bot.Bot, redisClient *ri.Client) error {

	if err := bot.Stop(); err != nil {
		log.Printf("Error stopping bot: %v", err)
	}

	if err := redisClient.Close(); err != nil {
		log.Printf("Error closing redis: %v", err)
	}

	return nil
}
