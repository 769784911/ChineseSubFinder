package backend

type ReplyCommon struct {
	Message string `json:"message,omitempty"`
	Data    string `json:"data,omitempty"` // 可选的附加说明，前端有则提示
}
