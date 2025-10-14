package bot

import (
	"context"
	"log"
	"me/config"
	"me/internal/bot/platforms/qq"
	"me/internal/bot/session"
	"me/internal/bot/types"
	"time"

	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// Bot 统筹管理多个消息平台，处理消息中转，维护会话状态
type Bot struct {
	RagGraph       compose.Runnable[map[string]any, *schema.Message]
	Config         *config.Config
	Platforms      []types.PlatformAdapter    // 根据 config 的配置来启用配置几个
	SessionManager *session.SessionManager    // 全局会话管理器
	MsgChan        chan types.PlatformMessage // 统一的消息接收 channel
	stopChan       chan struct{}
}

// NewBot 创建 Bot 实例
func NewBot(cfg *config.Config, graph compose.Runnable[map[string]any, *schema.Message]) *Bot {
	var platforms []types.PlatformAdapter

	// 创建统一的消息 channel
	msgChan := make(chan types.PlatformMessage, 100)

	// 初始化各个平台的适配器
	if cfg.Bot.QQ.Enabled {
		qqAdapter := qq.NewQQAdapter(cfg.Bot.QQ.NapCatWSURL, cfg.Bot.QQ.AccessToken)
		qqAdapter.SetMessageChannel(msgChan) // 设置消息推送目标
		platforms = append(platforms, qqAdapter)
	}
	/*
		if cfg.Bot.Wechat.Enabled {
			wechatAdapter := wechat.NewWechatAdapter(...)
			wechatAdapter.SetMessageChannel(msgChan)
			platforms = append(platforms, wechatAdapter)
		}
	*/

	// 创建会话管理器：保留10轮对话，30分钟过期
	sessionManager := session.NewSessionManager(10, 30*time.Minute)

	return &Bot{
		RagGraph:       graph,
		Config:         cfg,
		Platforms:      platforms,
		SessionManager: sessionManager,
		MsgChan:        msgChan,
		stopChan:       make(chan struct{}),
	}
}

// Start 启动 Bot，监听所有平台的消息
func (b *Bot) Start() error {
	log.Println("Starting bot...")

	// 启动所有平台适配器
	for _, platform := range b.Platforms {
		if err := platform.Start(); err != nil {
			log.Printf("Failed to start platform: %v", err)
			return err
		}
	}

	// 启动消息处理循环
	go b.processMessages()

	log.Println("Bot started successfully")
	return nil
}

// Stop 停止 Bot
func (b *Bot) Stop() error {
	log.Println("Stopping bot...")

	// 发送停止信号
	close(b.stopChan)

	// 停止所有平台适配器
	for _, platform := range b.Platforms {
		if err := platform.Stop(); err != nil {
			log.Printf("Error stopping platform: %v", err)
		}
	}

	log.Println("Bot stopped")
	return nil
}

// processMessages 处理来自所有平台的消息（事件驱动，无需轮询）
func (b *Bot) processMessages() {
	for {
		select {
		case <-b.stopChan:
			log.Println("Message processor stopped")
			return
		case msg := <-b.MsgChan:
			// 收到消息后立即处理
			b.handleMessage(msg)
		}
	}
}

// handleMessage 处理单条消息
func (b *Bot) handleMessage(msg types.PlatformMessage) {
	// 获取或创建会话
	sess := b.SessionManager.GetOrCreateSession(&msg)

	log.Printf("Received message from %s | Content: %s",
		sess.GetSessionInfo(), msg.Message)

	// 添加用户消息到会话历史
	sess.ConversationManager.AddUserMessage(msg.Message)

	// 准备 RAG Graph 的输入
	input := map[string]any{
		"query":        msg.Message,
		"chat_history": sess.ConversationManager.GetHistories(),
	}

	// 调用 RAG Graph 处理
	response, err := b.RagGraph.Invoke(context.TODO(), input)
	if err != nil {
		log.Printf("Error invoking RAG graph: %v", err)
		return
	}

	// 添加助手回复到会话历史
	sess.ConversationManager.AddAssistantMessage(response)

	log.Printf("Response to %s | Content: %s",
		sess.GetSessionInfo(), response.Content)

	// TODO: 将回复发送回平台
	// 这里需要扩展 PlatformAdapter 接口，添加发送消息的方法
}

// GetSessionStats 获取会话统计信息（用于调试和监控）
func (b *Bot) GetSessionStats() map[string]interface{} {
	totalSessions := b.SessionManager.GetSessionCount()
	activeSessions := b.SessionManager.GetActiveSessions(5 * time.Minute)

	return map[string]interface{}{
		"total_sessions":  totalSessions,
		"active_sessions": len(activeSessions),
		"platforms":       len(b.Platforms),
	}
}
