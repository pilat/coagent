package controllerapi

// BoxInfo is an existing box of a project.
type BoxInfo struct {
	WorkDir     string `json:"work_dir"`
	ProjectName string `json:"project_name"`
	// ForImage is the image as pipelines name it; empty for the project's box for the default image.
	ForImage string `json:"for_image,omitempty"`
	Image    string `json:"image"`
	Running  bool   `json:"running"`
	// ContainerID is Docker's full id.
	ContainerID string `json:"container_id"`
}

// BoxListData holds the existing boxes and the default image.
type BoxListData struct {
	Boxes           []BoxInfo `json:"boxes"`
	DefaultBoxImage string    `json:"default_box_image"`
}

// SecretInfo names a secret of the boxes and the only hosts its value may go to. It never holds the value.
type SecretInfo struct {
	Name  string   `json:"name"`
	Hosts []string `json:"hosts"`
}
