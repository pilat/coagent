package egress

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
)

const (
	virtualKeyPrefix = "coagent-virtual-"
	basicScheme      = "Basic "
)

// Secret is a real value and the only hosts it may be sent to.
type Secret struct {
	Name  string
	Value string
	Hosts []string
}

// NewKeys returns one agent's virtual keys by the names of their secrets.
func (p *Proxy) NewKeys() map[string]string {
	keys := make(map[string]string, len(p.secrets))

	for _, secret := range p.secrets {
		keys[secret.Name] = virtualKeyPrefix + rand.Text()
	}

	return keys
}

// replacers holds, per listed host, only the secrets that may go there.
func (p *Proxy) replacers(keys map[string]string) map[string]*strings.Replacer {
	pairs := make(map[string][]string)

	for _, secret := range p.secrets {
		if keys[secret.Name] == "" {
			continue
		}

		for _, host := range secret.Hosts {
			pairs[host] = append(pairs[host], keys[secret.Name], secret.Value)
		}
	}

	replacers := make(map[string]*strings.Replacer, len(pairs))
	for host, values := range pairs {
		replacers[host] = strings.NewReplacer(values...)
	}

	return replacers
}

func listedHosts(secrets []Secret) map[string]struct{} {
	hosts := make(map[string]struct{})

	for _, secret := range secrets {
		for _, host := range secret.Hosts {
			hosts[host] = struct{}{}
		}
	}

	return hosts
}

// exchangeKeys puts the real values into the headers of a request that leaves for their host over HTTPS.
func exchangeKeys(header http.Header, replacer *strings.Replacer) {
	if replacer == nil {
		return
	}

	for name, values := range header {
		switch name {
		case "Connection", "Upgrade", "Te":
			continue
		}

		for i, value := range values {
			if name == "Authorization" {
				value = exchangeBasic(value, replacer)
			}

			values[i] = replacer.Replace(value)
		}
	}
}

func exchangeBasic(value string, replacer *strings.Replacer) string {
	if len(value) < len(basicScheme) || !strings.EqualFold(value[:len(basicScheme)], basicScheme) {
		return value
	}

	credentials, err := base64.StdEncoding.DecodeString(value[len(basicScheme):])
	if err != nil {
		return value
	}

	return basicScheme + base64.StdEncoding.EncodeToString([]byte(replacer.Replace(string(credentials))))
}
