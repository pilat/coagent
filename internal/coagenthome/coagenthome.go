package coagenthome

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// DirName is the coagent home directory name under the user's home.
	DirName = ".coagent"

	ConfigFileName    = "config.yaml"
	SettingsFileName  = "settings.json"
	SecretsFileName   = "secrets"
	SocketFileName    = "daemon.sock"
	APISocketFileName = "api.sock"
	// AgentSocketFileName keeps tree-token calls apart from public clients and daemon status.
	AgentSocketFileName = "agent.sock"
	// EgressSocketFileName is where the relays of boxes reach the network.
	EgressSocketFileName = "egress.sock"
	// EgressCertificateFileName is the public half of the egress proxy's authority.
	EgressCertificateFileName = "egress-ca.pem"
	// BoxGitConfigFileName stands in for the system's Git settings in a box.
	BoxGitConfigFileName = "gitconfig"
	// BoxTrustBundlePath keeps Git and other clients on the bundle prepared inside a box.
	BoxTrustBundlePath = "/usr/local/share/coagent-ca-bundle.crt"
	// BoxSSHConfigFileName and BoxKnownHostsFileName are for the ssh of boxes: the names it may use, the server's host key.
	BoxSSHConfigFileName  = "ssh_config"
	BoxKnownHostsFileName = "ssh_known_hosts"
	// BoxRuntimeDir is where a box sees the runtime directory, and BoxExecutableFileName the server's image in it.
	BoxRuntimeDir         = "/run/coagent"
	BoxExecutableFileName = "coagent"
	LockFileName          = "daemon.lock"
	DBFileName            = "daemon.db"
	PendingApplyFileName  = "pending-apply.json"
	// WebTokenFileName lives in WebDirName, which no box mounts.
	WebTokenFileName = "token"
	// legacyWebTokenFileName is where an earlier build kept the web token, directly in the home.
	legacyWebTokenFileName = "web.token"

	ProjectsDirName       = "projects"
	CacheDirName          = "cache"
	CatalogDirName        = "catalog"
	MarketplacesDirName   = "marketplaces"
	ProcessesDirName      = "processes"
	MCPAttachmentsDirName = "mcp-attachments"
	InputFilesDirName     = "input-files"
	SentFilesDirName      = "sent-files"
	MCPSkillsDirName      = "mcp-skills"
	SkillFilesDirName     = "skill-files"
	WebDirName            = "web"
	// RuntimeDirName holds what every box mounts: the agent and egress sockets and a copy of the running image.
	RuntimeDirName = "runtime"
	// WorktreesDirName holds worktrees that earlier versions created.
	WorktreesDirName = "worktrees"
)

var startupUserHome = resolveStartupUserHome()

// UserHome returns the current user's home directory.
func UserHome() (string, error) {
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}

	if runningUnderGoTest() && insideDirectory(userHome, startupUserHome) {
		return "", errors.New(
			"refusing to use the inherited user home or a path beneath it in a test: isolate HOME under t.TempDir()",
		)
	}

	return userHome, nil
}

// Dir returns the coagent home directory (~/.coagent).
func Dir() (string, error) {
	userHome, err := UserHome()
	if err != nil {
		return "", err
	}

	return filepath.Join(userHome, DirName), nil
}

// Join returns a path under the coagent home.
func Join(elem ...string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}

	return filepath.Join(append([]string{dir}, elem...)...), nil
}

// PrepareWebDir creates the web client's 0700 directory and moves a token an
// earlier build left at ~/.coagent/web.token into it, mode and inode intact.
func PrepareWebDir() (string, error) {
	dir, err := Join(WebDirName)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create web directory: %w", err)
	}

	err = os.Rename(filepath.Join(filepath.Dir(dir), legacyWebTokenFileName), filepath.Join(dir, WebTokenFileName))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("move the web token into %s: %w", dir, err)
	}

	return dir, nil
}

// PrepareRuntimeDir creates the 0700 runtime directory and clears what an earlier server left only for some configurations.
func PrepareRuntimeDir() (string, error) {
	dir, err := Join(RuntimeDirName)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create runtime directory: %w", err)
	}

	for _, name := range []string{EgressCertificateFileName, BoxSSHConfigFileName, BoxKnownHostsFileName} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("remove %s of an earlier server: %w", name, err)
		}
	}

	return dir, nil
}

// ProcessProjectDir returns the process-artifact directory owned by one project.
func ProcessProjectDir(projectID int64) (string, error) {
	name, err := ProcessProjectDirName(projectID)
	if err != nil {
		return "", err
	}

	return Join(ProcessesDirName, name)
}

// ProcessProjectDirName returns the stable directory name beneath processes.
func ProcessProjectDirName(projectID int64) (string, error) {
	if projectID <= 0 {
		return "", fmt.Errorf("invalid process project id %d", projectID)
	}

	return "project-" + strconv.FormatInt(projectID, 10), nil
}

// ProcessOutputName names output relative to the processes directory; callers must validate the process ID.
func ProcessOutputName(projectID, sessionID int64, processID string) (string, error) {
	project, err := ProcessProjectDirName(projectID)
	if err != nil {
		return "", fmt.Errorf("name process output: %w", err)
	}

	return filepath.Join(project, strconv.FormatInt(sessionID, 10), processID+".output"), nil
}

func resolveStartupUserHome() string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	return dir
}

func runningUnderGoTest() bool {
	name := filepath.Base(os.Args[0])
	name = strings.TrimSuffix(name, ".exe")

	return strings.HasSuffix(name, ".test")
}

func insideDirectory(path, root string) bool {
	path = canonicalPath(path)
	root = canonicalPath(root)

	if path == "" || root == "" {
		return false
	}

	if path == root {
		return true
	}

	if filepath.Dir(root) == root {
		return false
	}

	rel, err := filepath.Rel(root, path)

	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func canonicalPath(path string) string {
	if path == "" {
		return ""
	}

	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = resolved
	}

	return filepath.Clean(path)
}
