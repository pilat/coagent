package configops

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

// The digits-only hash pins the quoting: unquoted, it would parse as a number.
var (
	webHash   = strings.Repeat("1", 64)
	otherHash = strings.Repeat("a", 64)
	oldHash   = strings.Repeat("b", 64)
	webEdit   = APIClientEdit{Listen: "127.0.0.1:7878", ID: "web", TokenSHA256: webHash}
)

func TestEnsureAPIClient_EditsOnlyTheLinesItNeeds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  string
		want string
	}{
		{
			name: "no document",
			doc:  "",
			want: "api:\n  listen: \"127.0.0.1:7878\"\n  clients:\n    - id: web\n      role: operator\n" +
				"      token_sha256: \"" + webHash + "\"\n",
		},
		{
			name: "comment-only document",
			doc:  "# nothing yet\n",
			want: "# nothing yet\n\napi:\n  listen: \"127.0.0.1:7878\"\n  clients:\n    - id: web\n" +
				"      role: operator\n      token_sha256: \"" + webHash + "\"\n",
		},
		{
			name: "retired sandbox section keeps its exact bytes",
			doc:  "# operator notes\nsandbox:\n    enabled: false  # keep\n    unknown: 1\n",
			want: "# operator notes\nsandbox:\n    enabled: false  # keep\n    unknown: 1\n\n" +
				"api:\n  listen: \"127.0.0.1:7878\"\n  clients:\n    - id: web\n      role: operator\n" +
				"      token_sha256: \"" + webHash + "\"\n",
		},
		{
			name: "no api section keeps comments, blank lines and indentation as a prefix",
			doc:  "# operator notes\nprojects_root:    /srv/p   # aligned\n\n\nbox:\n    image: example/image\n",
			want: "# operator notes\nprojects_root:    /srv/p   # aligned\n\n\nbox:\n    image: example/image\n\n" +
				"api:\n  listen: \"127.0.0.1:7878\"\n  clients:\n    - id: web\n      role: operator\n" +
				"      token_sha256: \"" + webHash + "\"\n",
		},
		{
			name: "four-space api without listen gets listen and the entry before the first dash",
			doc: "api:\n    # who may call\n    clients:\n        - id: other\n          role: operator\n" +
				"          token_sha256: " + otherHash + "\n\nbox:\n    image: example/image\n",
			want: "api:\n    listen: \"127.0.0.1:7878\"\n    # who may call\n    clients:\n" +
				"        - id: web\n          role: operator\n          token_sha256: \"" + webHash + "\"\n" +
				"        - id: other\n          role: operator\n" +
				"          token_sha256: " + otherHash + "\n\nbox:\n    image: example/image\n",
		},
		{
			name: "wide dash spacing and an indentless sequence take the dash column",
			doc: "api:\n  listen: 127.0.0.2:9000\n  clients:\n  -   id: other\n      role: app\n" +
				"      token_sha256: " + otherHash + "\n",
			want: "api:\n  listen: 127.0.0.2:9000\n  clients:\n  - id: web\n    role: operator\n" +
				"    token_sha256: \"" + webHash + "\"\n  -   id: other\n      role: app\n" +
				"      token_sha256: " + otherHash + "\n",
		},
		{
			name: "api without clients gets a clients block",
			doc:  "api:\n  listen: 127.0.0.1:7000 # mine\nbox:\n  image: example/image\n",
			want: "api:\n  clients:\n    - id: web\n      role: operator\n      token_sha256: \"" + webHash + "\"\n" +
				"  listen: 127.0.0.1:7000 # mine\nbox:\n  image: example/image\n",
		},
		{
			name: "existing entry with an unquoted hash",
			doc: "api:\n  listen: 127.0.0.1:7878\n  clients:\n    - id: web\n      role: operator\n" +
				"      token_sha256: " + oldHash + "   # rotated by hand\n",
			want: "api:\n  listen: 127.0.0.1:7878\n  clients:\n    - id: web\n      role: operator\n" +
				"      token_sha256: " + webHash + "   # rotated by hand\n",
		},
		{
			name: "existing entry with a quoted hash after another client",
			doc: "api:\n  listen: 127.0.0.1:7878\n  clients:\n    - id: other\n      role: operator\n" +
				"      token_sha256: " + otherHash + "\n    - token_sha256: '" + oldHash + "'\n      id: web\n" +
				"      role: operator\n",
			want: "api:\n  listen: 127.0.0.1:7878\n  clients:\n    - id: other\n      role: operator\n" +
				"      token_sha256: " + otherHash + "\n    - token_sha256: '" + webHash + "'\n      id: web\n" +
				"      role: operator\n",
		},
		{
			name: "CRLF document",
			doc:  "api:\r\n  clients:\r\n    - id: other\r\n      role: operator\r\n      token_sha256: " + otherHash + "\r\n",
			want: "api:\r\n  listen: \"127.0.0.1:7878\"\r\n  clients:\r\n    - id: web\r\n      role: operator\r\n" +
				"      token_sha256: \"" + webHash + "\"\r\n    - id: other\r\n      role: operator\r\n" +
				"      token_sha256: " + otherHash + "\r\n",
		},
		{
			name: "no final newline",
			doc:  "box:\n  image: example/image",
			want: "box:\n  image: example/image\n\napi:\n  listen: \"127.0.0.1:7878\"\n  clients:\n    - id: web\n" +
				"      role: operator\n      token_sha256: \"" + webHash + "\"\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, err := EnsureAPIClient([]byte(tt.doc), webEdit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(out))

			cfg, err := config.ParseUnifiedConfig(out)
			require.NoError(t, err)

			web := cfg.API.Clients[0]
			if web.ID != "web" {
				web = cfg.API.Clients[len(cfg.API.Clients)-1]
			}

			assert.Equal(t, config.APIClientEntry{ID: "web", Role: config.APIRoleOperator, TokenSHA256: webHash}, web)
		})
	}
}

func TestEnsureAPIClient_IPv6ListenIsQuoted(t *testing.T) {
	t.Parallel()

	out, err := EnsureAPIClient(nil, APIClientEdit{Listen: "[::1]:7878", ID: "web", TokenSHA256: webHash})
	require.NoError(t, err)

	cfg, err := config.ParseUnifiedConfig(out)
	require.NoError(t, err)
	assert.Equal(t, "[::1]:7878", cfg.API.Listen)
}

func TestEnsureAPIClient_RefusesShapesItCannotEditInPlace(t *testing.T) {
	t.Parallel()

	client := "      - id: other\n        role: operator\n        token_sha256: " + otherHash + "\n"
	tests := []struct {
		name string
		doc  string
		want error
	}{
		{name: "flow api", doc: "api: {listen: 127.0.0.1:7878}\n", want: errAPIShape},
		{name: "flow clients", doc: "api:\n  clients: []\n", want: errAPIShape},
		{name: "null api", doc: "api:\nbox:\n  image: example/image\n", want: errAPIShape},
		{name: "flow root", doc: "{box: {image: example/image}}\n", want: errAPIShape},
		{name: "empty listen", doc: "api:\n  listen: \"\"\n  clients:\n" + client, want: errAPIEmptyListen},
		{name: "null listen", doc: "api:\n  listen: ~\n", want: errAPIEmptyListen},
		{name: "aliased clients", doc: "api:\n  clients: *missing\n"},
		{name: "clients merged into api", doc: "api:\n  <<:\n    clients:\n" + client, want: errAPIDrift},
		{
			name: "entry whose hash comes from a merge",
			doc: "api:\n  clients:\n    - &o\n      id: other\n      role: operator\n      token_sha256: " + otherHash +
				"\n    - <<: *o\n      id: web\n",
			want: errAPIShape,
		},
		{name: "second document", doc: "box:\n  image: example/image\n...\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, err := EnsureAPIClient([]byte(tt.doc), webEdit)
			require.Error(t, err)
			assert.Nil(t, out)

			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)
			}
		})
	}
}

// The verification refuses a role app entry it would otherwise leave as app.
func TestEnsureAPIClient_RefusesToKeepAnotherRole(t *testing.T) {
	t.Parallel()

	doc := "api:\n  clients:\n    - id: web\n      role: app\n      token_sha256: " + oldHash + "\n"
	out, err := EnsureAPIClient([]byte(doc), webEdit)
	require.ErrorIs(t, err, errAPIDrift)
	assert.Nil(t, out)
}
