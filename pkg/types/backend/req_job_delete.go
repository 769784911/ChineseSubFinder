package backend

// ReqJobDelete 删除（取消）一个任务
type ReqJobDelete struct {
	Id string `json:"id"` // 任务的唯一 ID
}
