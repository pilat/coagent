package controllerapi

// BoxInfo is a project's existing box.
type BoxInfo struct {
	WorkDir     string `json:"work_dir"`
	ProjectName string `json:"project_name"`
	Image       string `json:"image"`
	Running     bool   `json:"running"`
}

// BoxListData holds the existing boxes and the image a new one is created from.
type BoxListData struct {
	Boxes       []BoxInfo `json:"boxes"`
	NewBoxImage string    `json:"new_box_image"`
}

// SecretInfo names a secret of the boxes and the only hosts its value may go to. It never holds the value.
type SecretInfo struct {
	Name  string   `json:"name"`
	Hosts []string `json:"hosts"`
}
