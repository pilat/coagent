package environment

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// BoxRef names a box. A project has one for the default image and one for each image that its pipelines name.
type BoxRef struct {
	ProjectID int64
	WorkDir   string
	// Image is the one a pipeline names; empty means the default image.
	Image string
}

type boxKey struct {
	projectID int64
	image     string
}

// volumeName keeps the boxes of two coagent homes on one engine apart. The boxes of one project share the volume.
func volumeName(home string, projectID int64) string {
	return "coagent-" + shortSum(home) + "-" + strconv.FormatInt(projectID, 10)
}

// boxName is the volume's name for the default image, so a box keeps its name when that image changes.
func boxName(home string, projectID int64, image string) string {
	name := volumeName(home, projectID)
	if image == "" {
		return name
	}

	return name + "-" + shortSum(image)
}

// projectOfBox accepts only the name that this home gives to a box for image.
func projectOfBox(home, name, image string) (int64, bool) {
	volume := name
	if image != "" {
		volume = strings.TrimSuffix(name, "-"+shortSum(image))
	}

	_, id, _ := strings.CutLast(volume, "-")
	projectID, err := strconv.ParseInt(id, 10, 64)

	return projectID, err == nil && boxName(home, projectID, image) == name
}

func shortSum(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:4])
}
