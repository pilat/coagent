package egress

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthority_CoversTheListedHosts(t *testing.T) {
	t.Parallel()
	hosts := []string{listedTestHost, "api.example.test"}
	authority, err := newAuthority(hosts)
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(authority.leaf.Certificate[0])
	require.NoError(t, err)
	for _, host := range hosts {
		_, err := leaf.Verify(x509.VerifyOptions{Roots: listedRoots(t, authority.certificate), DNSName: host})
		require.NoError(t, err)
	}
	for _, host := range []string{"unlisted.example.com", "other.example.test", "example.test"} {
		_, err := leaf.Verify(x509.VerifyOptions{Roots: listedRoots(t, authority.certificate), DNSName: host})
		require.Error(t, err)
	}
	block, rest := pem.Decode(authority.certificate)
	require.NotNil(t, block)
	assert.Equal(t, "CERTIFICATE", block.Type)
	assert.Empty(t, rest)
	issuer, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	assert.True(t, issuer.IsCA)
	assert.NoError(t, issuer.CheckSignatureFrom(issuer))
}
