package sessionevent

// Context carries the next request's size, window and estimate by part.
type Context struct {
	Used        int            `json:"used"`
	Max         int            `json:"max"`
	Approximate bool           `json:"approximate"`
	Available   bool           `json:"available"`
	Parts       map[string]int `json:"parts"`
}
