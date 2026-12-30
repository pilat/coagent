package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (d docker) folderLabels(ctx context.Context, filters ...string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, d.inspectionTimeout())
	defer cancel()

	args := make([]string, 0, 6+2*len(filters))
	args = append(args, "volume", "ls", "--filter", "label="+boxFolderLabel,
		"--format", `{{.Name}} {{json (.Label "`+boxFolderLabel+`")}}`)

	for _, filter := range filters {
		args = append(args, "--filter", filter)
	}

	volumes, err := d.call(ctx, args...)
	if err != nil {
		return nil, err
	}

	folders := make(map[string]string)

	for line := range strings.Lines(volumes) {
		name, label, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")

		var folder string
		if err := json.Unmarshal([]byte(label), &folder); err != nil {
			return nil, fmt.Errorf("read the folder of box %s: %w", name, err)
		}

		folders[name] = folder
	}

	return folders, nil
}

func volumeFilter(name string) string {
	return "volume=" + name
}

func boxHomeFilter(home string) string {
	return "label=" + boxHomeLabel + "=" + home
}
