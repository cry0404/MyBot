package tools

import (
	"context"
	"fmt"
	"me/internal/bot/protocols/onebot"
	"strconv"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

// SendMessageInput 发送消息的输入参数
type SendMessageInput struct {
	MessageType string `json:"message_type,omitempty" jsonschema:"enum=private,enum=group,description=Optional. Defaults to 'private' if omitted."`
	UserID      string `json:"user_id" jsonschema:"required,description=QQ user ID to send message to. Required for private messages. Use the user_id from context."`
	GroupID     string `json:"group_id" jsonschema:"description=QQ group ID to send message to. Required for group messages (set to '0' for private messages). Use the group_id from context."`
	Message     string `json:"message" jsonschema:"required,description=The actual message content to send to the user. This should be your answer to the user's question."`
}

// SendMessageOutput 发送消息的输出结果
type SendMessageOutput struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// MessageSender 消息发送器接口
type MessageSender interface {
	SendMessage(messageType string, userID, groupID int64, message string) error
}

// sendMessageFunc 实际的发送消息函数
// tool 的实现可以直接从接口实现，也可以绑定本地类似于
//type InvokeFunc[T, D any] func(ctx context.Context, input T) (output D, err error) 的函数
// 然后使用 NewTool 方法创建成 tool 绑定给 Node
// 最后是使用 infertool 最为优雅

// 满足函数接口的闭包
func sendMessageFunc(sender MessageSender) func(ctx context.Context, input *SendMessageInput) (*SendMessageOutput, error) {
	return func(ctx context.Context, input *SendMessageInput) (*SendMessageOutput, error) {

		// 若未提供 message_type，则默认使用 private
		if input.MessageType == "" {
			input.MessageType = onebot.MessageTypePrivate
		}

		userID, err := strconv.ParseInt(input.UserID, 10, 64)
		if err != nil && input.UserID != "" {
			return &SendMessageOutput{
				Success: false,
				Message: fmt.Sprintf("invalid user_id: %v", err),
			}, nil
		}

		groupID, err := strconv.ParseInt(input.GroupID, 10, 64)
		if err != nil && input.GroupID != "" {
			return &SendMessageOutput{
				Success: false,
				Message: fmt.Sprintf("invalid group_id: %v", err),
			}, nil
		}

		if input.MessageType == onebot.MessageTypePrivate && userID == 0 {
			return &SendMessageOutput{
				Success: false,
				Message: "user_id is required for private message",
			}, nil
		}

		if input.MessageType == onebot.MessageTypeGroup && groupID == 0 {
			return &SendMessageOutput{
				Success: false,
				Message: "group_id is required for group message",
			}, nil
		}

		err = sender.SendMessage(input.MessageType, userID, groupID, input.Message)
		if err != nil {
			return &SendMessageOutput{
				Success: false,
				Message: fmt.Sprintf("failed to send message: %v", err),
			}, nil
		}

		return &SendMessageOutput{
			Success: true,
			Message: "message sent successfully",
		}, nil
	}
}

// NewQQSendMessageTool 创建 QQ 发送消息的 Tool
// 这里使用的是 websocket
func NewQQSendMessageTool(sender MessageSender) (tool.InvokableTool, error) {
	return utils.InferTool(
		"send_qq_message",
		"Send a message reply to QQ user or group. You MUST use this tool to send your answer back to the user. The message_type, user_id, and group_id will be provided in the context.",
		sendMessageFunc(sender),
	)
}
