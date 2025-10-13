package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"me/config"
	"me/internal/rag"
	"me/internal/redis"
	"os"
	"strings"
)

func main() {
	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal("failed to load config: ", err)
	}

	ctx := context.Background()

	// ==================== 索引构建部分 ====================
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
		fmt.Println("Index structure exists but no data found, building index...")
		err = rag.IndexStore2Redis(splitter, indexer, cfg.RAG.DocsDir)
		if err != nil {
			log.Fatal("failed to create index in redis: ", err)
		}
		fmt.Println("Index built successfully!")
	} else {
		fmt.Println("Index already exists with data, skipping index building...")
	}

	// ==================== RAG Chatbot 部分 ====================
	ragGraph, err := createRAGGraph(ctx, cfg)
	if err != nil {
		log.Fatal("failed to create RAG graph: ", err)
	}

	// 创建对话管理器（保留最近 10 轮对话）
	conversation := rag.NewConversationManager(10)

	// 交互式循环问答
	fmt.Println("\n=== RAG Chatbot Started ===")
	fmt.Println("Commands:")
	fmt.Println("  - Type your question to chat")
	fmt.Println("  - Type 'clear' to clear conversation history")
	fmt.Println("  - Type 'history' to show conversation count")
	fmt.Println("  - Type 'exit' or 'quit' to exit")
	fmt.Println("=============================")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("You: ")
		if !scanner.Scan() {
			break
		}

		userQuery := strings.TrimSpace(scanner.Text())

		// 处理特殊命令
		switch strings.ToLower(userQuery) {
		case "exit", "quit":
			fmt.Println("\nGoodbye!")
			return
		case "clear":
			conversation.Clear()
			fmt.Println("\n[Conversation history cleared]")
			fmt.Println()
			continue
		case "history":
			fmt.Printf("\n[Current conversation: %d rounds]\n\n", conversation.GetHistoryCount())
			continue
		case "":
			continue
		}

		// 使用 Graph 执行查询
		result, err := ragGraph.Invoke(ctx, map[string]any{
			"query":             userQuery,
			"message_histories": conversation.GetHistories(),
		})
		if err != nil {
			fmt.Printf("\nError: %v\n\n", err)
			continue
		}

		// 输出回答
		fmt.Printf("\nCry: %s\n\n", result.Content)

		// 更新历史记录
		conversation.AddUserMessage(userQuery)
		conversation.AddAssistantMessage(result)
	}

	if err := scanner.Err(); err != nil {
		log.Fatal("Error reading input: ", err)
	}
}
