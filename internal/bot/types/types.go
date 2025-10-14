package types

import "time"

type PlatformAdapter interface {
	Start() error
	Stop() error

	SetMessageChannel(chan<- PlatformMessage) // 设置消息推送的目标 channel
}

type PlatformMessage struct {
	Platform    string // 哪个平台发过来的
	TimeStamp   time.Time
	MessageID   int64
	UserID      int64
	GroupID     int64 // 0 表示私聊
	Message     string
	MessageType string // "private" 或 "group"
	SenderName  string
}
