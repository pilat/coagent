package configapply

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
)

type refusalOps struct {
	configops.Service
	stageRejected bool
	reason        string
}

func TestConfigurationRefusals_UseTheDocumentToolsMask(t *testing.T) {
	for _, action := range []string{"problem", "save", "apply", "discard"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			f.write(t, strings.Replace(f.document(t), "team/box:1", "team/box:2", 1))
			f.service.ops = &refusalOps{
				Service:       f.ops,
				stageRejected: action == "problem",
				reason:        "fixture refusal for " + f.literal,
			}
			revision := config.RevisionOf([]byte(f.document(t)))
			var text string
			var err error
			switch action {
			case "problem":
				var current Configuration
				current, err = f.service.Configuration()
				require.NoError(t, err)
				text = current.Problem
			case "save":
				image := "team/box:3"
				_, err = f.service.Save(t.Context(), revision, Change{BoxImage: &image}, noCheck)
			case "apply":
				err = f.service.Apply(t.Context(), revision)
			case "discard":
				_, err = f.service.Discard(t.Context(), revision)
			}
			if action != "problem" {
				require.Error(t, err)
				text = err.Error()
			}
			assert.Contains(t, text, "fixture refusal for [REDACTED]")
			assert.NotContains(t, text, f.literal)
		})
	}
}

func TestConfiguration_ProblemIncludesTheParserReason(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Repeat("# note\n", 13)+"box: image: invalid\n")
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Contains(t, current.Problem, "yaml: line 14: mapping values are not allowed in this context")
}

func TestSave_UsesTheExistingSecretValidationReason(t *testing.T) {
	for _, kind := range []string{"name", "host"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := newConfigurationFixture(t)
			before := f.document(t)
			secret := BoxSecret{Name: "SECOND_VALUE", Hosts: []string{"https://invalid.example.com"}}
			want := `box.secrets.SECOND_VALUE: "https://invalid.example.com" is not a plain lower-case DNS name`
			if kind == "name" {
				secret = BoxSecret{Name: "INVALID-NAME", Hosts: []string{"api.example.com"}}
				want = "box.secrets.INVALID-NAME: name is not an environment variable name"
			}
			_, err := f.service.Save(t.Context(), f.revision(t), Change{PutBoxSecret: &secret}, noCheck)
			require.ErrorContains(t, err, want)
			assert.Equal(t, before, f.document(t))
		})
	}
}

func TestReferableNames_StillListsEligibleNamesForAnInvalidImage(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	document := []byte(strings.Replace(f.document(t), "team/box:1", "-invalid", 1))
	_, err := config.ParseAndResolve(document, f.secrets)
	require.Error(t, err)
	boxes, providers := referableNames(document, f.secrets)
	assert.Equal(t, []string{"FIRST_VALUE", "SECOND_VALUE"}, boxes)
	assert.Equal(t, []string{"SECOND_VALUE"}, providers)
}

func (o *refusalOps) StageEdit(candidate []byte) (*configops.Staged, configops.Verdict) {
	if o.stageRejected {
		return nil, configops.Reject("", errors.New(o.reason))
	}

	return o.Service.StageEdit(candidate)
}

func (o *refusalOps) Commit(*configops.Staged, configops.Pending) configops.Verdict {
	return configops.Reject("", errors.New(o.reason))
}
