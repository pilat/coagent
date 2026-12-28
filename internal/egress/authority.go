package egress

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"
)

// No agent outlives its server, so the certificates only have to outlive the server.
const certificateLifetime = 10 * 365 * 24 * time.Hour

// authority proves the listed hosts to boxes. Its private keys never leave this process.
type authority struct {
	certificate []byte // PEM.
	leaf        tls.Certificate
}

func newAuthority(hosts []string) (*authority, error) {
	issuerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate the authority's key: %w", err)
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate the listed hosts' key: %w", err)
	}

	now := time.Now()
	issuer := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "coagent egress proxy"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(certificateLifetime),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	hostsTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()),
		Subject:      pkix.Name{CommonName: "coagent listed hosts"},
		NotBefore:    issuer.NotBefore,
		NotAfter:     issuer.NotAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     hosts,
	}

	issuerDER, err := x509.CreateCertificate(rand.Reader, issuer, issuer, issuerKey.Public(), issuerKey)
	if err != nil {
		return nil, fmt.Errorf("create the authority's certificate: %w", err)
	}

	parent, err := x509.ParseCertificate(issuerDER)
	if err != nil {
		return nil, fmt.Errorf("read the authority's certificate: %w", err)
	}

	leafDER, err := x509.CreateCertificate(rand.Reader, hostsTemplate, parent, leafKey.Public(), issuerKey)
	if err != nil {
		return nil, fmt.Errorf("create the listed hosts' certificate: %w", err)
	}

	return &authority{
		certificate: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuerDER}),
		leaf:        tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey},
	}, nil
}
