package onebot

// OneBot v11 事件结构 - 支持所有事件类型
type Event struct {
	// 通用字段
	Time     int64  `json:"time"`
	SelfID   int64  `json:"self_id"`
	PostType string `json:"post_type"` // message/notice/request/meta_event

	// 消息事件字段 (post_type = "message")
	MessageType string `json:"message_type,omitempty"` // private/group
	SubType     string `json:"sub_type,omitempty"`
	MessageID   int64  `json:"message_id,omitempty"`
	UserID      int64  `json:"user_id,omitempty"`
	GroupID     int64  `json:"group_id,omitempty"`
	Message     string `json:"message,omitempty"`
	RawMessage  string `json:"raw_message,omitempty"`
	Sender      struct {
		UserID   int64  `json:"user_id"`
		Nickname string `json:"nickname"`
	} `json:"sender,omitempty"`

	// 元事件字段 (post_type = "meta_event")
	MetaEventType string `json:"meta_event_type,omitempty"` // heartbeat/lifecycle
	Status        struct {
		Online bool `json:"online"`
		Good   bool `json:"good"`
	} `json:"status,omitempty"`
	Interval int64 `json:"interval,omitempty"`

	// 通知事件字段 (post_type = "notice")
	NoticeType string `json:"notice_type,omitempty"` // group_upload/group_admin/group_decrease 等

	// 请求事件字段 (post_type = "request")
	RequestType string `json:"request_type,omitempty"` // friend/group
	Comment     string `json:"comment,omitempty"`      // 请求说明
	Flag        string `json:"flag,omitempty"`         // 请求标识
}

// PostType 常量
const (
	PostTypeMessage   = "message"
	PostTypeNotice    = "notice"
	PostTypeRequest   = "request"
	PostTypeMetaEvent = "meta_event"
)

// MessageType 常量
const (
	MessageTypePrivate = "private"
	MessageTypeGroup   = "group"
)

// MetaEventType 常量
const (
	MetaEventTypeHeartbeat = "heartbeat"
	MetaEventTypeLifecycle = "lifecycle"
)

type SendMessageRequest struct {
	Action string            `json:"action"`
	Params SendMessageParams `json:"params"`
	Echo   string            `json:"echo,omitempty"`
}

type SendMessageParams struct {
	MessageType string `json:"message_type"` // private/group
	UserID      int64  `json:"user_id,omitempty"`
	GroupID     int64  `json:"group_id,omitempty"`
	Message     string `json:"message"`
}

// SendMessageResponse 发送消息的响应
type SendMessageResponse struct {
	Status  string `json:"status"`
	RetCode int    `json:"retcode"`
	Data    struct {
		MessageID int64 `json:"message_id"`
	} `json:"data"`
	Echo string `json:"echo"`
}
