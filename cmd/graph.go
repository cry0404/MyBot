package main

import (
	"context"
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

// createRAGGraph 创建支持历史记录和 Tool 的 RAG Graph
// 输入: map[string]any {"query": string, "message_histories": []*schema.Message, "message_type": string, "user_id": int64, "group_id": int64}
// 输出: *schema.Message
func createRAGGraph(ctx context.Context, cfg *config.Config, qqAdapter *qq.QQAdapter) (compose.Runnable[map[string]any, *schema.Message], error) {
	// 注册全局回调处理器
	//callbacks.AppendGlobalHandlers(&LoggerCallbacks{})

	redisClient, err := redis.NewRedis(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create redis client failed: %w", err)
	}

	embedder := rag.NewEmbedder(ctx, cfg.Embedder)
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
		schema.SystemMessage("你现在需要基于检索到的内容，模仿 cry 的口吻来回答交流。注意，你现在就是 cry, 你不应该照搬我的博客中的内容，而是应该有总结有自己思想的简洁提炼回答。回答完成后，请使用 send_qq_message 工具发送消息给用户。"),
		schema.MessagesPlaceholder("message_histories", true), // 插入历史对话
		schema.UserMessage(`Context:
{context}

Question: {query}

Answer based on the context above:`),
	)

	const (
		nodeRetriever = "retriever"
		nodeFormatter = "formatter"
		nodeTemplate  = "template"
		nodeModel     = "model"
		nodeTools     = "tools"
	)

	g := compose.NewGraph[map[string]any, *schema.Message]()

	_ = g.AddLambdaNode(nodeRetriever,
		compose.InvokableLambda(func(ctx context.Context, input map[string]any) (map[string]any, error) {
			query := input["query"].(string)
			docs, err := retriever.Retrieve(ctx, query)
			if err != nil {
				return nil, fmt.Errorf("retrieve failed: %w", err)
			}

			input["documents"] = docs
			return input, nil
		}),
	)

	_ = g.AddLambdaNode(nodeFormatter,
		compose.InvokableLambda(func(ctx context.Context, input map[string]any) (map[string]any, error) {
			docs := input["documents"].([]*schema.Document)
			query := input["query"].(string)
			histories := input["message_histories"].([]*schema.Message)

			var contextStr string
			for i, doc := range docs {
				contextStr += fmt.Sprintf("\n[Document %d]:\n%s\n", i+1, doc.Content)
			}

			return map[string]any{
				"context":           contextStr,
				"query":             query,
				"message_histories": histories, // 传递历史记录到模板
			}, nil
		}),
	)

	_ = g.AddChatTemplateNode(nodeTemplate, chatTpl)
	_ = g.AddChatModelNode(nodeModel, chatModel)
	_ = g.AddToolsNode(nodeTools, toolsNode)

	_ = g.AddEdge(compose.START, nodeRetriever)
	_ = g.AddEdge(nodeRetriever, nodeFormatter)
	_ = g.AddEdge(nodeFormatter, nodeTemplate)
	_ = g.AddEdge(nodeTemplate, nodeModel)
	_ = g.AddEdge(nodeModel, nodeTools)
	_ = g.AddEdge(nodeTools, compose.END)

	return g.Compile(ctx)
}
