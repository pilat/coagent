package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckBoxImage(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		image string
		want  string
	}{
		{name: "default"},
		{name: "tag", image: "team/box:stable"},
		{name: "digest", image: "registry.example.com:5000/team/box@sha256:" + strings.Repeat("a", 64)},
		{name: "at the byte limit", image: strings.Repeat("a", 512)},
		{name: "option", image: "--privileged", want: "must not start with '-' or contain whitespace"},
		{name: "space", image: "team/box stable", want: "must not start with '-' or contain whitespace"},
		{name: "unicode space", image: "team/box\u2003stable", want: "must not start with '-' or contain whitespace"},
		{name: "control", image: "team/box\x00", want: "must not start with '-' or contain whitespace"},
		{name: "too long", image: strings.Repeat("a", 513), want: "must not be longer than 512 bytes"},
		{name: "byte length", image: strings.Repeat("é", 257), want: "must not be longer than 512 bytes"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := CheckBoxImage(test.image)
			cfg := &UnifiedConfig{Box: BoxConfig{Image: test.image}}
			if test.want == "" {
				require.NoError(t, err)
				require.NoError(t, cfg.validateBox())
				return
			}

			require.EqualError(t, err, test.want)
			require.EqualError(t, cfg.validateBox(), "box.image "+test.want)
		})
	}
}
