package config

import (
	"slices"
	"strings"
)

var (
	// BoxProxyEnvironment preserves the proxy order used when containers are created.
	BoxProxyEnvironment = []string{"HTTP_PROXY", "HTTPS_PROXY", "FTP_PROXY", "NO_PROXY", "ALL_PROXY"}

	// BoxEnvironment names variables reserved for server-owned box settings.
	BoxEnvironment = []string{
		"PATH",
		"HOME",
		"LANG",
		"TZ",
		"GIT_CONFIG_COUNT",
		"GIT_CONFIG_KEY_0",
		"GIT_CONFIG_VALUE_0",
		"GIT_CONFIG_SYSTEM",
		"COAGENT_TREE",
		"SSL_CERT_FILE",
		"CURL_CA_BUNDLE",
		"REQUESTS_CA_BUNDLE",
		"NODE_EXTRA_CA_CERTS",
		"NODE_USE_ENV_PROXY",
		"GIT_SSL_CAINFO",
		"HTTP_PROXY",
		"http_proxy",
		"HTTPS_PROXY",
		"https_proxy",
		"FTP_PROXY",
		"ftp_proxy",
		"NO_PROXY",
		"no_proxy",
		"ALL_PROXY",
		"all_proxy",
	}
)

// ReservedInBox reports whether only the server may set name for the programs of a box.
func ReservedInBox(name string) bool {
	return slices.Contains(BoxEnvironment, name) || strings.HasPrefix(name, "GIT_CONFIG")
}
