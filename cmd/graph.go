package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"me/config"
	"me/internal/bot/platforms/qq"
	"me/internal/llm"
	"me/internal/rag"
	"me/internal/redis"
	"me/tools"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// LoggerCallbacks 实现日志回调，用于监控 Graph 执行过程
type LoggerCallbacks struct{}

func (l *LoggerCallbacks) OnStart(ctx context.Context, info *callbacks.RunInfo, input callbacks.CallbackInput) context.Context {
	log.Printf("[START] name: %v, type: %v, component: %v", info.Name, info.Type, info.Component)
	if inputData, err := json.MarshalIndent(input, "", "  "); err == nil {
		log.Printf("[START] Input: %s", string(inputData))
	}
	return ctx
}

func (l *LoggerCallbacks) OnEnd(ctx context.Context, info *callbacks.RunInfo, output callbacks.CallbackOutput) context.Context {
	log.Printf("[END] name: %v, type: %v, component: %v", info.Name, info.Type, info.Component)
	return ctx
}

func (l *LoggerCallbacks) OnError(ctx context.Context, info *callbacks.RunInfo, err error) context.Context {
	log.Printf("[ERROR] name: %v, type: %v, component: %v, error: %v", info.Name, info.Type, info.Component, err)
	return ctx
}

func (l *LoggerCallbacks) OnEndWithStreamOutput(ctx context.Context, info *callbacks.RunInfo, output *schema.StreamReader[callbacks.CallbackOutput]) context.Context {
	log.Printf("[END_STREAM] name: %v, type: %v, component: %v", info.Name, info.Type, info.Component)
	return ctx
}

func (l *LoggerCallbacks) OnStartWithStreamInput(ctx context.Context, info *callbacks.RunInfo, input *schema.StreamReader[callbacks.CallbackInput]) context.Context {
	log.Printf("[START_STREAM] name: %v, type: %v, component: %v", info.Name, info.Type, info.Component)
	return ctx
}

// getMapKeys 获取 map 的所有 key（用于调试）
func getMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// createRAGGraph 创建支持历史记录和 Tool 的 RAG Graph
// 输入: map[string]any {"query": string, "message_histories": []*schema.Message, "message_type": string, "user_id": int64, "group_id": int64}
// 输出: *schema.Message
func createRAGGraph(ctx context.Context, cfg *config.Config, qqAdapter *qq.QQAdapter) (compose.Runnable[map[string]any, *schema.Message], error) {
	// 注册全局回调处理器
	if cfg.LogLevel == "debug" {
		callbacks.AppendGlobalHandlers(&LoggerCallbacks{})
	}
	redisClient, err := redis.NewRedis(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create redis client failed: %w", err)
	}

	embedder := rag.NewEmbedder(ctx, cfg.RAG.Embedder)
	retriever := rag.NewRetriever(redisClient, embedder, cfg.RAG.IndexName)
	baseChatModel := llm.NewChatModel(ctx, cfg.ChatModel)

	// 创建发送消息的 Tool
	sendMsgTool, err := tools.NewQQSendMessageTool(qqAdapter)
	if err != nil {
		return nil, fmt.Errorf("failed to create send message tool: %w", err)
	}

	toolInfo, err := sendMsgTool.Info(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get tool info: %w", err)
	}

	chatModel, err := baseChatModel.WithTools([]*schema.ToolInfo{toolInfo})
	if err != nil {
		return nil, fmt.Errorf("failed to bind tools to chat model: %w", err)
	}

	toolsNode, err := compose.NewToolNode(ctx, &compose.ToolsNodeConfig{
		Tools: []tool.BaseTool{sendMsgTool},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create tools node: %w", err)
	}

	// ChatTemplate 支持历史记录
	chatTpl := prompt.FromMessages(schema.FString,
		schema.SystemMessage(cfg.Bot.Prompt),

		schema.MessagesPlaceholder("message_histories", true), // 插入历史对话
		schema.UserMessage(`检索上下文:
{context}

{query}

请基于检索内容回答问题，并使用工具发送回复。`),
	)

	const (
		nodeRetriever    = "retriever"
		nodeFormatter    = "formatter"
		nodeDebug        = "debug"
		nodeBranch       = "branch"
		nodeTemplate     = "template"
		nodeModel        = "model"
		nodeTools        = "tools"
		nodeToolsHandler = "tools_handler"
	)

	g := compose.NewGraph[map[string]any, *schema.Message]()

	//_ =
	_ = g.AddLambdaNode(nodeRetriever,
		compose.InvokableLambda(func(ctx context.Context, input map[string]any) (map[string]any, error) {
			log.Printf("[Retriever] Input keys: %v", getMapKeys(input))
			query := input["query"].(string)
			docs, err := retriever.Retrieve(ctx, query)
			if err != nil {
				return nil, fmt.Errorf("retrieve failed: %w", err)
			}

			input["documents"] = docs
			log.Printf("[Retriever] Output keys: %v", getMapKeys(input))
			return input, nil
		}),
	)

	_ = g.AddLambdaNode(nodeFormatter,
		compose.InvokableLambda(func(ctx context.Context, input map[string]any) (map[string]any, error) {
			log.Printf("[Formatter] Input keys: %v", getMapKeys(input))

			docs := input["documents"].([]*schema.Document)
			query := input["query"].(string)
			histories := input["message_histories"].([]*schema.Message)

			messageType, ok := input["message_type"].(string)
			if !ok {
				log.Printf("[Formatter] Warning: message_type not found, using default 'private'")
				messageType = "private"
			}

			userID, ok := input["user_id"].(int64)
			if !ok {
				log.Printf("[Formatter] Warning: user_id not found, using default 0")
				userID = 0
			}

			groupID, ok := input["group_id"].(int64)
			if !ok {
				log.Printf("[Formatter] Warning: group_id not found, using default 0")
				groupID = 0
			}

			var contextStr string
			for i, doc := range docs {
				contextStr += fmt.Sprintf("\n[Document %d]:\n%s\n", i+1, doc.Content)
			}

			enrichedQuery := fmt.Sprintf(`用户问题: %s

回复目标信息:
- 消息类型(message_type): %s
- 用户ID(user_id): %d
- 群组ID(group_id): %d

重要：你必须使用 send_qq_message 工具发送回复，参数从上面的回复目标信息中获取。`,
				query, messageType, userID, groupID)

			output := map[string]any{
				"context":           contextStr,
				"query":             enrichedQuery,
				"message_histories": histories,
			}

			log.Printf("[Formatter] Output keys: %v", getMapKeys(output))
			return output, nil
		}),
	)

	// 调试节点 - 打印所有字段
	if cfg.LogLevel == "debug" {
		_ = g.AddLambdaNode(nodeDebug,
			compose.InvokableLambda(func(ctx context.Context, input map[string]any) (map[string]any, error) {
				log.Printf("[Debug] Input keys: %v", getMapKeys(input))
				for k, v := range input {
					if k != "message_histories" && k != "context" {
						log.Printf("[Debug] %s = %v (type: %T)", k, v, v)
					}
				}
				return input, nil
			}),
		)
	}

	_ = g.AddChatTemplateNode(nodeTemplate, chatTpl)
	_ = g.AddChatModelNode(nodeModel, chatModel)
	_ = g.AddToolsNode(nodeTools, toolsNode)

	// 添加 Lambda 节点处理 ToolsNode 的输出（[]*schema.Message -> *schema.Message）
	_ = g.AddLambdaNode(nodeToolsHandler,
		compose.InvokableLambda(func(ctx context.Context, input []*schema.Message) (*schema.Message, error) {
			// ToolsNode 返回的是工具调用结果的消息数组
			// 返回最后一条消息（通常是工具执行结果）
			if len(input) == 0 {
				return &schema.Message{
					Role:    schema.Assistant,
					Content: "No tool response",
				}, nil
			}
			return input[len(input)-1], nil
		}),
	)

	_ = g.AddEdge(compose.START, nodeRetriever)

	//======== 根据发回来的内容在这里做过滤，然后来选择 memos 等内容 =====
	_ = g.AddEdge(nodeRetriever, nodeFormatter)

	if cfg.LogLevel == "debug" {
		_ = g.AddEdge(nodeFormatter, nodeDebug)
		_ = g.AddEdge(nodeDebug, nodeTemplate)
	} else {
		_ = g.AddEdge(nodeFormatter, nodeTemplate)
	}
		_ = g.AddEdge(nodeTemplate, nodeModel)
	// 添加条件分支：如果消息包含 ToolCall，则执行工具；否则直接结束
	_ = g.AddBranch(nodeModel, compose.NewGraphBranch(
		func(ctx context.Context, msg *schema.Message) (string, error) {
			if len(msg.ToolCalls) > 0 {
				log.Printf("[Graph] ChatModel generated tool call, routing to ToolsNode")
				return nodeTools, nil
			}
			log.Printf("[Graph] ChatModel did not generate tool call, ending")
			return compose.END, nil
		},
		map[string]bool{
			nodeTools:   true,
			compose.END: true,
		},
	))

	_ = g.AddEdge(nodeTools, nodeToolsHandler)
	_ = g.AddEdge(nodeToolsHandler, compose.END)

	return g.Compile(ctx)
}
