package main

import (
	"context"
	"fmt"
	"log"
	"me/config"
	"me/internal/llm"
	"me/internal/rag"
	"me/internal/redis"

	//	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	//ri "github.com/redis/go-redis/v9"
)

/*
type Config struct {
	redis  *ri.Client
	indexer
	retriever
	embedder
}*/

// 在 main.go 中初始化一个通用的 Config 实例
func main() {
	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal("failed to load config: ", err)
	}

	ctx := context.Background()

	redisClient, err := redis.NewRedis(ctx, cfg)
	if err != nil {
		log.Fatal("create redis failed: ", err)
	}

	embedder := rag.NewEmbedder(ctx, cfg.Embedder)
	splitter := rag.NewSplitter(ctx)
	indexer := rag.Newindexer(redisClient, embedder)

	// 判断索引是否已经建立
	isFirstLoad := !redis.IndexExists(ctx, redisClient, cfg.RAG.IndexName)

	if isFirstLoad {
		fmt.Println("First load detected, building index...")
		err = rag.IndexStore2Redis(splitter, indexer, cfg.RAG.DocsDir)
		if err != nil {
			log.Fatal("failed to create index in redis: ", err)
		}
		fmt.Println("Index built successfully!")
	} else {
		fmt.Println("Index already exists, skipping index building...")
	}

	// 初始化 Retriever
	retriever := rag.NewRetriver(redisClient, embedder, cfg.RAG.IndexName)

	// 使用配置初始化 ChatModel
	chatModel := llm.NewChatModel(ctx, cfg.ChatModel)

	// 定义一个测试查询
	userQuery := "cry 是一个怎样的人？"

	// 方案1: 最简单直接的方式（推荐先用这个跑起来）
	fmt.Println("=== Starting RAG Query ===")
	fmt.Printf("Query: %s\n\n", userQuery)

	// 1. 检索相关文档
	docs, err := retriever.Retrieve(ctx, userQuery)
	if err != nil {
		log.Fatal("retrieval failed: ", err)
	}

	fmt.Printf("Retrieved %d documents\n", len(docs))

	// 2. 构建 prompt - 将检索到的文档整合到提示词中
	var contextStr string
	for i, doc := range docs {
		contextStr += fmt.Sprintf("\n[Document %d]:\n%s\n", i+1, doc.Content)
	}

	promptContent := fmt.Sprintf(`Based on the following context, please answer the question.

Context:
%s

Question: %s

Answer:`, contextStr, userQuery)

	// 3. 调用 LLM
	messages := []*schema.Message{
		schema.UserMessage(promptContent),
	}

	resp, err := chatModel.Generate(ctx, messages)
	if err != nil {
		log.Fatal("chat model generate failed: ", err)
	}

	// 4. 输出结果
	fmt.Println("\n=== RAG Response ===")
	fmt.Println(resp.Content)
}
