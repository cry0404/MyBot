package qq

import (
	"fmt"
	"log"
	"me/internal/bot/protocols/onebot"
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
			var event onebot.Event
			err := q.conn.ReadJSON(&event)
			if err != nil {
				log.Printf("Error reading message from QQ: %v", err)
				return
			}

			// 根据事件类型分别处理
			switch event.PostType {
			case onebot.PostTypeMessage:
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

			case onebot.PostTypeMetaEvent:
				// 心跳包用来检测连接状态
				if event.MetaEventType == onebot.MetaEventTypeHeartbeat {
					// Status 可能是对象或字符串，需要类型断言
					if statusMap, ok := event.Status.(map[string]interface{}); ok {
						online, _ := statusMap["online"].(bool)
						good, _ := statusMap["good"].(bool)
						log.Printf("[QQ] Heartbeat received - online: %v, good: %v, interval: %dms",
							online, good, event.Interval)
					} else {
						log.Printf("[QQ] Heartbeat received - interval: %dms", event.Interval)
					}
				} else {
					log.Printf("[QQ] Meta event: %s", event.MetaEventType)
				}

			case onebot.PostTypeNotice:
				// 通知事件（群成员变动、好友添加等）
				log.Printf("[QQ] Notice event - subtype: %s, user_id: %d", event.SubType, event.UserID)

			case onebot.PostTypeRequest:
				// 请求事件（加好友请求、加群请求等）
				log.Printf("[QQ] Request event - subtype: %s, user_id: %d", event.SubType, event.UserID)
			case "message_sent":
				log.Printf("[QQ] Sent success")
			default:
				log.Printf("[QQ] Unknown event type: %s", event.PostType)
			}
		}
	}
}

// convertToPlatformMessage 将 OneBot 事件转换为平台无关的消息格式
func (q *QQAdapter) convertToPlatformMessage(event *onebot.Event) types.PlatformMessage {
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

// SendMessage 发送消息到 QQ
func (q *QQAdapter) SendMessage(messageType string, userID, groupID int64, message string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.isRunning || q.conn == nil {
		return fmt.Errorf("QQ adapter is not running")
	}

	request := onebot.SendMessageRequest{
		Action: "send_msg",
		Params: onebot.SendMessageParams{
			MessageType: messageType,
			UserID:      userID,
			GroupID:     groupID,
			Message:     message,
		},
	}

	err := q.conn.WriteJSON(request)
	if err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	log.Printf("[QQ] Message sent successfully - type: %s, user: %d, group: %d",
		messageType, userID, groupID)
	return nil
}
