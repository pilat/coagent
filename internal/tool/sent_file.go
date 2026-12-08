package tool

// SentFile announces a kept copy alongside the tool result's durable commit.
type SentFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Text string `json:"text"`
}
