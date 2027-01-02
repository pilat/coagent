package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

var (
	differenceKinds = map[controllerapi.DifferenceKind]coagentv1.ConfigurationDifference_Kind{
		controllerapi.DifferenceDefaultBoxImage: coagentv1.ConfigurationDifference_KIND_DEFAULT_BOX_IMAGE,
		controllerapi.DifferenceBoxSecret:       coagentv1.ConfigurationDifference_KIND_BOX_SECRET,
		controllerapi.DifferenceBoxSSHName:      coagentv1.ConfigurationDifference_KIND_BOX_SSH_NAME,
		controllerapi.DifferenceOther:           coagentv1.ConfigurationDifference_KIND_OTHER,
		controllerapi.DifferenceProvider:        coagentv1.ConfigurationDifference_KIND_PROVIDER,
		controllerapi.DifferenceModel:           coagentv1.ConfigurationDifference_KIND_MODEL,
		controllerapi.DifferenceDefaultModel:    coagentv1.ConfigurationDifference_KIND_DEFAULT_MODEL,
	}
	differenceChanges = map[controllerapi.DifferenceChange]coagentv1.ConfigurationDifference_Change{
		controllerapi.DifferenceAdded:   coagentv1.ConfigurationDifference_CHANGE_ADDED,
		controllerapi.DifferenceChanged: coagentv1.ConfigurationDifference_CHANGE_CHANGED,
		controllerapi.DifferenceRemoved: coagentv1.ConfigurationDifference_CHANGE_REMOVED,
	}
)

type configurationService struct{}

func (configurationService) GetConfiguration(
	ctx context.Context,
	_ *coagentv1.GetConfigurationRequest,
) (*coagentv1.GetConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	current, err := author.control.Configuration(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.GetConfigurationResponse{
		Revision:         current.Revision,
		Saved:            configurationSettings(current.Saved),
		Problem:          current.Problem,
		InUse:            configurationSettings(current.InUse),
		RestartPending:   current.RestartPending,
		Pending:          configurationDifferences(current.Pending),
		RolledBack:       current.RolledBack,
		Refused:          configurationDifferences(current.Refused),
		SecretNames:      current.SecretNames,
		ProviderKeyNames: current.ProviderKeyNames,
	}
	for _, entry := range current.SSHNames {
		response.SshNames = append(response.SshNames, &coagentv1.SSHName{
			Name:    entry.Name,
			User:    entry.User,
			Port:    entry.Port,
			Problem: entry.Problem,
		})
	}

	return response, nil
}

func (configurationService) ChangeConfiguration(
	ctx context.Context,
	req *coagentv1.ChangeConfigurationRequest,
) (*coagentv1.ChangeConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	change, err := configurationChange(req)
	if err != nil {
		return nil, err
	}

	revision, err := author.control.ChangeConfiguration(ctx, req.GetRevision(), change)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ChangeConfigurationResponse{Revision: revision}, nil
}

func (configurationService) ApplyConfiguration(
	ctx context.Context,
	req *coagentv1.ApplyConfigurationRequest,
) (*coagentv1.ApplyConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.ApplyConfiguration(ctx, req.GetRevision()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ApplyConfigurationResponse{}, nil
}

func (configurationService) DiscardConfiguration(
	ctx context.Context,
	req *coagentv1.DiscardConfigurationRequest,
) (*coagentv1.DiscardConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	revision, err := author.control.DiscardConfiguration(ctx, req.GetRevision())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.DiscardConfigurationResponse{Revision: revision}, nil
}

func (configurationService) ListProviderModels(
	ctx context.Context,
	req *coagentv1.ListProviderModelsRequest,
) (*coagentv1.ListProviderModelsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	models, err := author.control.ListProviderModels(ctx, providerInfo(req.GetProvider()))
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ListProviderModelsResponse{ModelIds: models}, nil
}

func configurationSettings(settings *controllerapi.ConfigurationSettings) *coagentv1.Configuration {
	if settings == nil {
		return nil
	}

	saved := &coagentv1.Configuration{
		DefaultBoxImage: settings.DefaultBoxImage,
		BoxSshNames:     settings.BoxSSHNames,
		DefaultModel:    settings.DefaultModel,
	}
	for _, entry := range settings.BoxSecrets {
		saved.BoxSecrets = append(
			saved.BoxSecrets,
			&coagentv1.Secret{Name: entry.Name, Hosts: entry.Hosts},
		)
	}

	for _, entry := range settings.Providers {
		saved.Providers = append(saved.Providers, provider(entry))
	}

	for _, entry := range settings.Models {
		saved.Models = append(saved.Models, &coagentv1.ConfiguredModel{
			Id:             entry.ID,
			Provider:       entry.Provider,
			Tags:           entry.Tags,
			TimeoutSeconds: int32(entry.TimeoutSec),
		})
	}

	return saved
}

func configurationDifferences(
	differences []controllerapi.ConfigurationDifference,
) []*coagentv1.ConfigurationDifference {
	listed := make([]*coagentv1.ConfigurationDifference, 0, len(differences))
	for _, difference := range differences {
		listed = append(listed, &coagentv1.ConfigurationDifference{
			Kind:   differenceKinds[difference.Kind],
			Name:   difference.Name,
			Change: differenceChanges[difference.Change],
		})
	}

	return listed
}

func configurationChange(req *coagentv1.ChangeConfigurationRequest) (controllerapi.ConfigurationChange, error) {
	var change controllerapi.ConfigurationChange

	switch entry := req.GetChange().(type) {
	case *coagentv1.ChangeConfigurationRequest_DefaultBoxImage:
		change.DefaultBoxImage = &entry.DefaultBoxImage
	case *coagentv1.ChangeConfigurationRequest_PutBoxSecret:
		change.PutBoxSecret = &controllerapi.SecretInfo{
			Name:  entry.PutBoxSecret.GetName(),
			Hosts: entry.PutBoxSecret.GetHosts(),
		}
	case *coagentv1.ChangeConfigurationRequest_RemoveBoxSecret:
		change.RemoveBoxSecret = entry.RemoveBoxSecret
	case *coagentv1.ChangeConfigurationRequest_AddBoxSshName:
		change.AddBoxSSHName = entry.AddBoxSshName
	case *coagentv1.ChangeConfigurationRequest_RemoveBoxSshName:
		change.RemoveBoxSSHName = entry.RemoveBoxSshName
	case *coagentv1.ChangeConfigurationRequest_PutProvider:
		info := providerInfo(entry.PutProvider)
		change.PutProvider = &info
	case *coagentv1.ChangeConfigurationRequest_RemoveProvider:
		change.RemoveProvider = entry.RemoveProvider
	case *coagentv1.ChangeConfigurationRequest_RestoreProvider:
		change.RestoreProvider = entry.RestoreProvider
	case *coagentv1.ChangeConfigurationRequest_PutModel:
		change.PutModel = &controllerapi.ConfiguredModelInfo{
			ID:         entry.PutModel.GetId(),
			Provider:   entry.PutModel.GetProvider(),
			Tags:       entry.PutModel.GetTags(),
			TimeoutSec: int(entry.PutModel.GetTimeoutSeconds()),
		}
	case *coagentv1.ChangeConfigurationRequest_RemoveModel:
		change.RemoveModel = entry.RemoveModel
	case *coagentv1.ChangeConfigurationRequest_RestoreModel:
		change.RestoreModel = entry.RestoreModel
	case *coagentv1.ChangeConfigurationRequest_DefaultModel:
		change.DefaultModel = entry.DefaultModel
	default:
		return change, connect.Errorf(connect.CodeInvalidArgument, "change is required")
	}

	return change, nil
}

func provider(entry controllerapi.ProviderInfo) *coagentv1.Provider {
	return &coagentv1.Provider{
		Name:      entry.Name,
		Driver:    entry.Driver,
		KeySecret: entry.KeySecret,
		BaseUrl:   entry.BaseURL,
		SaFile:    entry.SAFile,
		Catalog:   entry.Catalog,
		KeyInFile: entry.KeyInFile,
	}
}

func providerInfo(entry *coagentv1.Provider) controllerapi.ProviderInfo {
	info := controllerapi.ProviderInfo{Name: entry.GetName(), Driver: entry.GetDriver()}
	if entry != nil {
		info.KeySecret = entry.KeySecret
		info.BaseURL = entry.BaseUrl
		info.SAFile = entry.SaFile
		info.Catalog = entry.Catalog
	}

	return info
}
