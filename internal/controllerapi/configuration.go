package controllerapi

import "context"

// Difference kinds and changes compare saved settings with those in use; they never carry values.
const (
	DifferenceDefaultBoxImage DifferenceKind = "box_image"
	DifferenceBoxSecret       DifferenceKind = "box_secret"
	DifferenceBoxSSHName      DifferenceKind = "box_ssh_name"
	DifferenceProvider        DifferenceKind = "provider"
	DifferenceModel           DifferenceKind = "model"
	DifferenceDefaultModel    DifferenceKind = "default_model"
	// DifferenceOther stands for every setting that ConfigurationSettings does not hold.
	DifferenceOther DifferenceKind = "other"

	DifferenceAdded   DifferenceChange = "added"
	DifferenceChanged DifferenceChange = "changed"
	DifferenceRemoved DifferenceChange = "removed"
)

// ConfigurationController reads and changes the operator's configuration file.
type ConfigurationController interface {
	Configuration(ctx context.Context) (*ConfigurationInfo, error)
	// ChangeConfiguration returns the revision it wrote.
	ChangeConfiguration(ctx context.Context, revision string, change ConfigurationChange) (string, error)
	// ApplyConfiguration restarts the daemon with the file of this revision.
	ApplyConfiguration(ctx context.Context, revision string) error
	// DiscardConfiguration returns the file to the one the daemon started with; it returns the revision it wrote.
	DiscardConfiguration(ctx context.Context, revision string) (string, error)
	// ListProviderModels checks an unsaved provider without a completion.
	ListProviderModels(ctx context.Context, change ProviderInfo) ([]string, error)
}

// ConfigurationInfo is what the configuration file says beside what the daemon uses.
// Settings are returned as written in the file.
type ConfigurationInfo struct {
	Revision string
	// Saved is nil when the file is not valid; Problem then says why.
	Saved   *ConfigurationSettings
	Problem string
	// InUse is nil when the daemon has no copy of the file it started with.
	InUse            *ConfigurationSettings
	RestartPending   bool
	Pending          []ConfigurationDifference
	RolledBack       bool
	Refused          []ConfigurationDifference
	SecretNames      []string
	ProviderKeyNames []string
	// SSHNames are the names of box.ssh in use.
	SSHNames []SSHNameInfo
}

// ConfigurationSettings are the settings that a ConfigurationChange can change.
type ConfigurationSettings struct {
	DefaultBoxImage string
	BoxSecrets      []SecretInfo
	BoxSSHNames     []string
	Providers       []ProviderInfo
	Models          []ConfiguredModelInfo
	DefaultModel    string
}

// SSHNameInfo is what the daemon learnt about a name of box.ssh at its start.
type SSHNameInfo struct {
	Name string
	User string
	Port string
	// Problem says why boxes cannot use the name; the user and the port are then empty.
	Problem string
}

// ProviderInfo omits key values; nil fields keep their saved values in a change.
type ProviderInfo struct {
	Name      string
	Driver    string
	KeySecret *string
	BaseURL   *string
	SAFile    *string
	Catalog   *string
	KeyInFile bool
}

// ConfiguredModelInfo holds the editable settings of a model.
type ConfiguredModelInfo struct {
	ID         string
	Provider   string
	Tags       []string
	TimeoutSec int
}

// DifferenceKind names what kind of setting differs.
type DifferenceKind string

// DifferenceChange names what happened to a setting.
type DifferenceChange string

// ConfigurationDifference names one setting that differs between two configurations.
type ConfigurationDifference struct {
	Kind   DifferenceKind
	Name   string
	Change DifferenceChange
}

// ConfigurationChange is one change of the file; exactly one field is set.
type ConfigurationChange struct {
	DefaultBoxImage  *string
	PutBoxSecret     *SecretInfo
	RemoveBoxSecret  string
	AddBoxSSHName    string
	RemoveBoxSSHName string
	PutProvider      *ProviderInfo
	RemoveProvider   string
	RestoreProvider  string
	PutModel         *ConfiguredModelInfo
	RemoveModel      string
	RestoreModel     string
	DefaultModel     string
}
