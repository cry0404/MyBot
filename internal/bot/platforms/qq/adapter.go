package qq

import (
	"net/http"
)

//与 qq send Message 有关的 tool 节点构造， 列出对应的工具信息
//应该是以 websocket 来通信
type QQAdapter struct {
	

	client  http.Client
}



func(q *QQAdapter) Start() {
	//建立一个 Websocket 的连接
}