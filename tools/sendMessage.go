package tools

import (
	"context"
	"fmt"
	"me/internal/bot/protocols/onebot"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

// SendMessageInput 发送消息的输入参数
type SendMessageInput struct {
	MessageType string `json:"message_type" jsonschema:"required,enum=private,enum=group,description=message type: private for direct message or group for group message"`
	UserID      int64  `json:"user_id" jsonschema:"description=user id for private message"`
	GroupID     int64  `json:"group_id" jsonschema:"description=group id for group message"`
	Message     string `json:"message" jsonschema:"required,description=the message content to send"`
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

//满足函数接口的闭包
func sendMessageFunc(sender MessageSender) func(ctx context.Context, input *SendMessageInput) (*SendMessageOutput, error) {
	return func(ctx context.Context, input *SendMessageInput) (*SendMessageOutput, error) {

		if input.MessageType == onebot.MessageTypePrivate && input.UserID == 0 {
			return &SendMessageOutput{
				Success: false,
				Message: "user_id is required for private message",
			}, nil
		}

		if input.MessageType == onebot.MessageTypeGroup && input.GroupID == 0 {
			return &SendMessageOutput{
				Success: false,
				Message: "group_id is required for group message",
			}, nil
		}


		err := sender.SendMessage(input.MessageType, input.UserID, input.GroupID, input.Message)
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
func NewQQSendMessageTool(sender MessageSender) (tool.InvokableTool, error) {
	return utils.InferTool(
		"send_qq_message",
		"Send a message to QQ user or group. Use this tool when you need to reply to the user.",
		sendMessageFunc(sender),
	)
}
