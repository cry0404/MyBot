package session

import (
	"fmt"
	"me/internal/bot/types"
	"me/internal/rag"
	"sync"
	"time"
)

// Session 表示一个会话，包含对话历史和元信息
type Session struct {
	ID                  string                   // 会话唯一标识
	Platform            string                   // 平台名称 (qq/wechat)
	MessageType         string                   // 消息类型 (private/group)
	UserID              int64                    // 用户ID（私聊时使用）
	GroupID             int64                    // 群组ID（群聊时使用）
	ConversationManager *rag.ConversationManager // 对话管理器
	LastActiveTime      time.Time                // 最后活跃时间
	Metadata            map[string]interface{}   // 扩展元数据
}

// SessionManager 会话管理器，管理所有平台的所有会话
type SessionManager struct {
	sessions      map[string]*Session // sessionID -> Session
	mu            sync.RWMutex        // 读写锁保护并发访问
	maxHistory    int                 // 每个会话的最大历史记录轮数
	sessionExpiry time.Duration       // 会话过期时间
}

// NewSessionManager 创建会话管理器
func NewSessionManager(maxHistory int, sessionExpiry time.Duration) *SessionManager {
	if maxHistory <= 0 {
		maxHistory = 10 // 默认保留10轮对话
	}
	if sessionExpiry <= 0 {
		sessionExpiry = 30 * time.Minute // 默认30分钟过期
	}

	sm := &SessionManager{
		sessions:      make(map[string]*Session),
		maxHistory:    maxHistory,
		sessionExpiry: sessionExpiry,
	}

	// 启动定期清理过期会话的协程
	go sm.cleanupExpiredSessions()

	return sm
}

// GenerateSessionID 根据消息生成会话ID
func GenerateSessionID(msg *types.PlatformMessage) string {
	if msg.MessageType == "private" {
		// 私聊：platform_private_userID
		return fmt.Sprintf("%s_private_%d", msg.Platform, msg.UserID)
	}
	// 群聊：platform_group_groupID
	return fmt.Sprintf("%s_group_%d", msg.Platform, msg.GroupID)
}

// GetOrCreateSession 获取或创建会话
func (sm *SessionManager) GetOrCreateSession(msg *types.PlatformMessage) *Session {
	sessionID := GenerateSessionID(msg)

	sm.mu.RLock()
	session, exists := sm.sessions[sessionID]
	sm.mu.RUnlock()

	if exists {
		// 更新最后活跃时间
		session.LastActiveTime = time.Now()
		return session
	}

	// 创建新会话
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// 双重检查，防止并发创建
	if session, exists := sm.sessions[sessionID]; exists {
		session.LastActiveTime = time.Now()
		return session
	}

	session = &Session{
		ID:                  sessionID,
		Platform:            msg.Platform,
		MessageType:         msg.MessageType,
		UserID:              msg.UserID,
		GroupID:             msg.GroupID,
		ConversationManager: rag.NewConversationManager(sm.maxHistory),
		LastActiveTime:      time.Now(),
		Metadata:            make(map[string]interface{}),
	}

	session.Metadata["sender_name"] = msg.SenderName
	session.Metadata["created_at"] = time.Now()

	sm.sessions[sessionID] = session
	return session
}

// GetSession 获取指定会话
func (sm *SessionManager) GetSession(sessionID string) (*Session, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	session, exists := sm.sessions[sessionID]
	return session, exists
}

// GetAllSessions 获取所有会话
func (sm *SessionManager) GetAllSessions() []*Session {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sessions := make([]*Session, 0, len(sm.sessions))
	for _, session := range sm.sessions {
		sessions = append(sessions, session)
	}
	return sessions
}

// DeleteSession 删除指定会话
func (sm *SessionManager) DeleteSession(sessionID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.sessions, sessionID)
}

// ClearSession 清空指定会话的对话历史
func (sm *SessionManager) ClearSession(sessionID string) {
	sm.mu.RLock()
	session, exists := sm.sessions[sessionID]
	sm.mu.RUnlock()

	if exists {
		session.ConversationManager.Clear()
		session.LastActiveTime = time.Now()
	}
}

// GetSessionCount 获取当前会话总数
func (sm *SessionManager) GetSessionCount() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.sessions)
}

// GetActiveSessions 获取指定时间内活跃的会话
func (sm *SessionManager) GetActiveSessions(since time.Duration) []*Session {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	threshold := time.Now().Add(-since)
	activeSessions := make([]*Session, 0)

	for _, session := range sm.sessions {
		if session.LastActiveTime.After(threshold) {
			activeSessions = append(activeSessions, session)
		}
	}

	return activeSessions
}

// cleanupExpiredSessions 定期清理过期会话
func (sm *SessionManager) cleanupExpiredSessions() {
	ticker := time.NewTicker(5 * time.Minute) // 每5分钟检查一次
	defer ticker.Stop()

	for range ticker.C {
		sm.mu.Lock()
		now := time.Now()
		expiredIDs := make([]string, 0)

		for id, session := range sm.sessions {
			if now.Sub(session.LastActiveTime) > sm.sessionExpiry {
				expiredIDs = append(expiredIDs, id)
			}
		}

		for _, id := range expiredIDs {
			delete(sm.sessions, id)
		}

		if len(expiredIDs) > 0 {
			fmt.Printf("Cleaned up %d expired sessions\n", len(expiredIDs))
		}

		sm.mu.Unlock()
	}
}

// GetSessionInfo 获取会话的可读信息（用于日志和调试）
func (s *Session) GetSessionInfo() string {
	if s.MessageType == "private" {
		return fmt.Sprintf("[%s|私聊|用户:%d|%s]",
			s.Platform, s.UserID, s.Metadata["sender_name"])
	}
	return fmt.Sprintf("[%s|群聊|群:%d]",
		s.Platform, s.GroupID)
}

// IsExpired 检查会话是否过期
func (s *Session) IsExpired(expiry time.Duration) bool {
	return time.Since(s.LastActiveTime) > expiry
}
