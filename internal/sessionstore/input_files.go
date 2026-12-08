package sessionstore

import "path/filepath"

const (
	InputAttributeFiles = "files"
	InputAttributeText  = "text"
)

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// TitleSource keeps model-facing file notes out of root titles.
func (in Input) TitleSource() string {
	if in.Content == "" && len(in.Files) != 0 {
		return filepath.Base(in.Files[0].Path)
	}

	return in.Content
}

func (in Input) storedContent() string {
	if in.FileNote == "" {
		return in.Content
	}

	if in.Content == "" {
		return in.FileNote
	}

	return in.Content + "\n\n" + in.FileNote
}

func (in Input) setFileAttributes(attributes map[string]any) {
	if len(in.Files) != 0 {
		attributes[InputAttributeFiles] = in.Files
		attributes[InputAttributeText] = in.Content
	}
}
