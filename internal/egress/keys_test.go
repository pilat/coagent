package egress

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewKeys_BelongToOneAgent(t *testing.T) {
	t.Parallel()
	proxy, err := New(
		[]Secret{{Name: "BOX_VALUE", Value: strings.Repeat("sample", 3), Hosts: []string{listedTestHost}}},
		Identity{},
		nil,
	)
	require.NoError(t, err)
	defer proxy.Close()
	first, second := proxy.NewKeys(), proxy.NewKeys()
	require.Len(t, first, 1)
	assert.True(t, strings.HasPrefix(first["BOX_VALUE"], virtualKeyPrefix))
	assert.NotEqual(t, first["BOX_VALUE"], second["BOX_VALUE"])
	assert.NotContains(t, first["BOX_VALUE"], strings.Repeat("sample", 3))
	header := http.Header{"Authorization": {"Basic invalid"}, "X-End": {"unchanged"}}
	exchangeKeys(header, nil)
	assert.Equal(t, "Basic invalid", header.Get("Authorization"))
	exchangeKeys(header, proxy.replacers(first)[listedTestHost])
	assert.Equal(t, "Basic invalid", header.Get("Authorization"))
	assert.Equal(t, "unchanged", header.Get("X-End"))
	assert.Empty(t, proxy.replacers(nil))
}

func TestExchangeKeys_LeavesHopHeadersAlone(t *testing.T) {
	header := http.Header{
		"Connection": {"virtual"}, "Upgrade": {"virtual"}, "Te": {"virtual"},
		"Authorization": {"Bearer virtual"},
	}
	exchangeKeys(header, strings.NewReplacer("virtual", "sample"))
	for _, name := range []string{"Connection", "Upgrade", "Te"} {
		assert.Equal(t, "virtual", header.Get(name), name)
	}
	assert.Equal(t, "Bearer sample", header.Get("Authorization"))
}
