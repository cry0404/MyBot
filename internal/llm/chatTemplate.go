package llm


import (
	"github.com/cloudwego/eino/components/prompt"
    "github.com/cloudwego/eino/schema"

)
/*
prompt.FromMessages()

    用于把多个 message 变成一个 chat template。

schema.Message{}

    schema.Message 是实现了 Format 接口的结构体，因此可直接构建 schema.Message{} 作为 template

schema.SystemMessage()

    此方法是构建 role 为 “system” 的 message 快捷方法

schema.AssistantMessage()

    此方法是构建 role 为 “assistant” 的 message 快捷方法

schema.UserMessage()

    此方法是构建 role 为 “user” 的 message 快捷方法

schema.ToolMessage()

    此方法是构建 role 为 “tool” 的 message 快捷方法

schema.MessagesPlaceholder()

    可用于把一个 []*schema.Message 插入到 message 列表中，常用于插入历史对话
*/
//将 retriver 得到的加到 template 中去

func ChatTemplate(chatMessage, historyMessage, retrievedMessage *schema.Message) prompt.ChatTemplate {

    return nil
}