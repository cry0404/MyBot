package rag

import (
	"github.com/cloudwego/eino/schema"
)

// ConversationManager 对话管理器，维护历史记录
type ConversationManager struct {
	histories  []*schema.Message
	maxHistory int // 最大保留的对话轮数
}

// NewConversationManager 创建对话管理器
func NewConversationManager(maxHistory int) *ConversationManager {
	if maxHistory <= 0 {
		maxHistory = 10 // 默认保留 10 轮对话
	}
	return &ConversationManager{
		histories:  make([]*schema.Message, 0),
		maxHistory: maxHistory,
	}
}

// AddUserMessage 添加用户消息
func (cm *ConversationManager) AddUserMessage(content string) {
	cm.histories = append(cm.histories, schema.UserMessage(content))
	cm.trimHistory()
}

// AddAssistantMessage 添加助手消息
func (cm *ConversationManager) AddAssistantMessage(message *schema.Message) {
	cm.histories = append(cm.histories, message)
	cm.trimHistory()
}

// GetHistories 获取历史记录
func (cm *ConversationManager) GetHistories() []*schema.Message {
	return cm.histories
}

// Clear 清空历史记录
func (cm *ConversationManager) Clear() {
	cm.histories = make([]*schema.Message, 0)
}

// GetHistoryCount 获取当前历史记录轮数
func (cm *ConversationManager) GetHistoryCount() int {
	return len(cm.histories) / 2
}

// trimHistory 保持历史记录在指定轮数内
func (cm *ConversationManager) trimHistory() {
	// 每轮对话包含 2 条消息（用户 + 助手）
	maxMessages := cm.maxHistory * 2
	if len(cm.histories) > maxMessages {
		cm.histories = cm.histories[len(cm.histories)-maxMessages:]
	}
}
