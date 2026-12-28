package egress

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
)

// The secret's variable is named, not its key, so the file suits every box.
const gitHostConfig = `[credential "https://%[1]s"]
	helper =
	helper = "!f() { if test \"$1\" = get && test -n \"$%[2]s\"; then printf 'username=x-access-token\\npassword=%%s\\n' \"$%[2]s\"; fi; }; f"
[url "https://%[1]s/"]
	insteadOf = git@%[1]s:
	insteadOf = ssh://git@%[1]s/
`

var gitQuote = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// Identity is the name and mail address of commits made in a box; an empty one is left out.
type Identity struct {
	Name  string
	Email string
}

// BoxFiles returns, by name, what boxes read from their runtime directory. None of it is secret.
func (p *Proxy) BoxFiles() map[string][]byte {
	files := map[string][]byte{coagenthome.BoxGitConfigFileName: p.gitConfig()}

	if len(p.listed) != 0 {
		files[coagenthome.EgressCertificateFileName] = p.authority.certificate
	}

	return files
}

// gitConfig gives a host with several secrets the first one by name. A project's own settings override all of it.
func (p *Proxy) gitConfig() []byte {
	var text strings.Builder

	text.WriteString("[include]\n\tpath = /etc/gitconfig\n[user]\n")

	if p.identity.Name != "" {
		fmt.Fprintf(&text, "\tname = \"%s\"\n", gitQuote.Replace(p.identity.Name))
	}

	if p.identity.Email != "" {
		fmt.Fprintf(&text, "\temail = \"%s\"\n", gitQuote.Replace(p.identity.Email))
	}

	if len(p.listed) != 0 {
		fmt.Fprintf(&text, "[http]\n\tsslCAInfo = %s\n", coagenthome.BoxTrustBundlePath)
	}

	written := make(map[string]bool)
	secrets := slices.SortedFunc(slices.Values(p.secrets), func(a, b Secret) int {
		return strings.Compare(a.Name, b.Name)
	})

	for _, secret := range secrets {
		for _, host := range secret.Hosts {
			if !written[host] {
				fmt.Fprintf(&text, gitHostConfig, host, secret.Name)
			}

			written[host] = true
		}
	}

	return []byte(text.String())
}
