package qq

import (
	"fmt"
	"log"
	"me/internal/bot/types"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// 与 qq send Message 有关的 tool 节点构造，列出对应的工具信息
// 应该是以 websocket 来通信
type QQAdapter struct {
	wsURL       string
	accessToken string
	conn        *websocket.Conn
	msgChan     chan<- types.PlatformMessage //推送消息到 Bot
	stopChan    chan struct{}
	mu          sync.Mutex
	isRunning   bool
}

func NewQQAdapter(url, accessToken string) *QQAdapter {
	return &QQAdapter{
		wsURL:       url,
		accessToken: accessToken,
		stopChan:    make(chan struct{}),
		isRunning:   false,
	}
}

// SetMessageChannel 设置消息推送的目标 channel
func (q *QQAdapter) SetMessageChannel(ch chan<- types.PlatformMessage) {
	q.msgChan = ch
}

// OneBot v11 事件结构 - 支持所有事件类型
type OneBotEvent struct {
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
}

func (q *QQAdapter) Start() error {
	q.mu.Lock()
	if q.isRunning {
		q.mu.Unlock()
		return fmt.Errorf("QQ adapter is already running")
	}
	q.mu.Unlock()

	url := q.wsURL
	if q.accessToken != "" {
		url = fmt.Sprintf("%s?access_token=%s", q.wsURL, q.accessToken)
	}

	// 建立 WebSocket 连接
	dialer := websocket.Dialer{}
	header := http.Header{}

	conn, resp, err := dialer.Dial(url, header)
	if err != nil {
		return fmt.Errorf("failed to connect to NapCat WebSocket: %w", err)
	}
	defer resp.Body.Close()

	q.mu.Lock()
	q.conn = conn
	q.isRunning = true
	q.mu.Unlock()

	log.Printf("QQ adapter connected to %s successfully", q.wsURL)

	// 启动消息接收协程
	go q.receiveMessages()

	return nil
}

func (q *QQAdapter) Stop() error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.isRunning {
		return nil
	}

	close(q.stopChan)

	// 关闭 WebSocket 连接
	if q.conn != nil {
		err := q.conn.Close()
		if err != nil {
			log.Printf("Error closing QQ WebSocket connection: %v", err)
		}
	}

	q.isRunning = false
	log.Println("QQ adapter stopped")
	return nil
}

// 持续接收 WebSocket 消息
func (q *QQAdapter) receiveMessages() {
	defer func() {
		q.mu.Lock()
		if q.conn != nil {
			q.conn.Close()
		}
		q.isRunning = false
		q.mu.Unlock()
		log.Println("QQ message receiver stopped")
	}()

	for {
		select {
		case <-q.stopChan:
			return
		default:
			var event OneBotEvent
			err := q.conn.ReadJSON(&event)
			if err != nil {
				log.Printf("Error reading message from QQ: %v", err)
				return
			}

			// 根据事件类型分别处理
			switch event.PostType {
			case "message":
				// 只有消息事件才转换并推送到 Bot 的统一 channel
				if q.msgChan != nil {
					msg := q.convertToPlatformMessage(&event)
					select {
					case q.msgChan <- msg:
					case <-time.After(5 * time.Second):
						log.Printf("Warning: Bot message channel is full, dropping message %d", event.MessageID)
					}
				} else {
					log.Printf("Warning: message channel not set, message %d dropped", event.MessageID)
				}

			case "meta_event":
				// 心跳包用来检测连接状态
				if event.MetaEventType == "heartbeat" {
					log.Printf("[QQ] Heartbeat received - online: %v, good: %v, interval: %dms",
						event.Status.Online, event.Status.Good, event.Interval)
				} else {
					log.Printf("[QQ] Meta event: %s", event.MetaEventType)
				}

			case "notice":
				// 通知事件（群成员变动、好友添加等）
				log.Printf("[QQ] Notice event - subtype: %s, user_id: %d", event.SubType, event.UserID)

			case "request":
				// 请求事件（加好友请求、加群请求等）
				log.Printf("[QQ] Request event - subtype: %s, user_id: %d", event.SubType, event.UserID)

			default:
				log.Printf("[QQ] Unknown event type: %s", event.PostType)
			}
		}
	}
}

func (q *QQAdapter) convertToPlatformMessage(event *OneBotEvent) types.PlatformMessage {
	return types.PlatformMessage{
		Platform:    "qq",
		TimeStamp:   time.Unix(event.Time, 0),
		MessageID:   event.MessageID,
		UserID:      event.UserID,
		GroupID:     event.GroupID,
		Message:     event.Message,
		MessageType: event.MessageType, // "private" 或 "group"
		SenderName:  event.Sender.Nickname,
	}
}
