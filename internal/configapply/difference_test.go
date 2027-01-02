package configapply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestConfiguration_NamesWhatWaitsAndNoValue(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	second := f.secrets["SECOND_VALUE"]
	f.write(t, strings.NewReplacer(
		"team/box:1", "team/box:2",
		"FIRST_VALUE: [api.example.com]", "SECOND_VALUE: [files.example.com]",
		f.literal, strings.Repeat("another", 3),
		"claude-one", "claude-two",
		"/srv/projects", "/srv/by-hand",
	).Replace(f.document(t)))

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, []Difference{
		{Kind: KindBoxImage, Change: Changed},
		{Kind: KindBoxSecret, Name: "FIRST_VALUE", Change: Removed},
		{Kind: KindBoxSecret, Name: "SECOND_VALUE", Change: Added},
		{Kind: KindProvider, Name: "main", Change: Changed},
		{Kind: KindModel, Name: "claude-one", Change: Removed},
		{Kind: KindModel, Name: "claude-two", Change: Added},
		{Kind: KindDefaultModel, Change: Changed},
		{Kind: KindOther, Change: Changed},
	}, current.Pending)
	assert.Equal(t, []BoxSecret{{Name: "FIRST_VALUE", Hosts: []string{"api.example.com"}}}, current.InUse.BoxSecrets)

	values := append(f.values(), strings.Repeat("another", 3))
	assert.Empty(t, valuesIn(configurationText(t, current), values))
	assert.Equal(t, []string{second}, valuesIn("claude-"+second, values), "the search does find a value")
}

func TestConfiguration_ACommentOrAValuePutBackDoesNotWait(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	changed := "team/box:2"
	back := "team/box:1"
	saved, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &changed}, noCheck)
	require.NoError(t, err)
	_, err = f.service.Save(t.Context(), saved, Change{BoxImage: &back}, noCheck)
	require.NoError(t, err)
	f.write(t, f.document(t)+"# a hand-written remark\n")

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
	assert.Empty(t, current.Pending)
}

func TestConfiguration_HostsInAnotherOrderDoNotWait(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	hosts := []string{"api.example.com", "files.example.com"}
	saved, err := f.service.Save(
		t.Context(), f.revision(t), Change{PutBoxSecret: &BoxSecret{Name: "FIRST_VALUE", Hosts: hosts}}, noCheck,
	)
	require.NoError(t, err)
	require.NoError(t, f.service.Booted(saved, false))

	turned := []string{"files.example.com", "api.example.com"}
	_, err = f.service.Save(
		t.Context(),
		saved,
		Change{PutBoxSecret: &BoxSecret{Name: "FIRST_VALUE", Hosts: turned}},
		noCheck,
	)
	require.NoError(t, err)
	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
}

func TestConfiguration_AnSSHNameWaitsForARestart(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(f.document(t), "box:\n", "box:\n  ssh: [nas, build]\n", 1))
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(f.document(t))), false))

	saved, err := f.service.Save(t.Context(), f.revision(t), Change{AddBoxSSHName: "git.example.org"}, noCheck)
	require.NoError(t, err)
	_, err = f.service.Save(t.Context(), saved, Change{RemoveBoxSSHName: "nas"}, noCheck)
	require.NoError(t, err)

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.Equal(t, []string{"build", "nas"}, current.InUse.BoxSSHNames)
	assert.Equal(t, []string{"build", "git.example.org"}, current.Saved.BoxSSHNames)
	assert.Equal(t, []Difference{
		{Kind: KindBoxSSHName, Name: "git.example.org", Change: Added},
		{Kind: KindBoxSSHName, Name: "nas", Change: Removed},
	}, current.Pending, "a name is never an other setting as well")
}

func TestConfiguration_SSHNamesInAnotherOrderDoNotWait(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(f.document(t), "box:\n", "box:\n  ssh: [nas, build]\n", 1))
	require.NoError(t, f.service.Booted(config.RevisionOf([]byte(f.document(t))), false))
	f.write(t, strings.Replace(f.document(t), "[nas, build]", "[build, nas, nas]", 1))

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
	assert.Equal(t, []string{"build", "nas"}, current.Saved.BoxSSHNames)
}

func TestConfiguration_AnEmptySSHListDoesNotWait(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	f.write(t, strings.Replace(f.document(t), "box:\n", "box:\n  ssh: []\n", 1))

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RestartPending)
	assert.Empty(t, current.Pending)
}

func TestDiscard_RestoresTheConfigurationInUseByteForByte(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	booted := f.document(t)
	stale := f.revision(t)
	f.write(t, strings.Replace(booted, "/srv/projects", "/srv/by-hand", 1))

	image := "team/box:2"
	saved, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image}, noCheck)
	require.NoError(t, err)

	_, err = f.service.Discard(t.Context(), stale)
	require.ErrorIs(t, err, ErrStale)

	restored, err := f.service.Discard(t.Context(), saved)
	require.NoError(t, err)
	assert.Equal(t, booted, f.document(t))
	assert.Equal(t, stale, restored)
	assert.Empty(t, f.service.Restart())

	pending, err := f.ops.LoadPending()
	require.NoError(t, err)
	backup, err := os.ReadFile(pending.BakPath)
	require.NoError(t, err)
	assert.Contains(t, string(backup), "/srv/by-hand", "the hand edit is not lost")
}

func TestConfiguration_ABrokenSecretsFileIsNoChangeOfTheConfiguration(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(f.path), "secrets"), []byte("OTHER=x\n"), 0o600))

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.NotEmpty(t, current.Problem)
	assert.False(t, current.RestartPending, "there is nothing to discard")
}

func TestDiscard_IsRefusedWithoutACopyOfTheConfigurationInUse(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	require.NoError(t, os.Remove(f.path+".booted"))
	f.write(t, f.document(t)+"spawn_favorites: [/srv]\n")

	current, err := f.service.Configuration()
	require.NoError(t, err)
	assert.True(t, current.RestartPending)
	assert.Nil(t, current.InUse)
	assert.Empty(t, current.Pending)
	_, err = f.service.Discard(t.Context(), current.Revision)
	require.ErrorIs(t, err, errNoCopy)
}

func TestConfiguration_NamesWhatARollbackTookBack(t *testing.T) {
	t.Parallel()
	f := newConfigurationFixture(t)
	image := "team/box:2"
	saved, err := f.service.Save(t.Context(), f.revision(t), Change{BoxImage: &image}, noCheck)
	require.NoError(t, err)
	require.NoError(t, f.service.Apply(t.Context(), saved))

	pending, err := f.ops.LoadPending()
	require.NoError(t, err)
	_, err = f.ops.ResolvePending(*pending, assert.AnError)
	require.NoError(t, err)

	next := New(f.ops, []string{f.literal}, nil)
	require.NoError(t, next.Booted(f.revision(t), true))
	current, err := next.Configuration()
	require.NoError(t, err)
	assert.True(t, current.RolledBack)
	assert.False(t, current.RestartPending)
	assert.Equal(t, []Difference{{Kind: KindBoxImage, Change: Changed}}, current.Refused)

	_, err = next.Save(t.Context(), current.Revision, Change{RemoveBoxSecret: "FIRST_VALUE"}, noCheck)
	require.NoError(t, err)
	current, err = next.Configuration()
	require.NoError(t, err)
	assert.False(t, current.RolledBack)
	assert.Empty(t, current.Refused)
}

func valuesIn(text string, values []string) []string {
	var found []string

	for _, value := range values {
		if strings.Contains(text, value) {
			found = append(found, value)
		}
	}

	return found
}
