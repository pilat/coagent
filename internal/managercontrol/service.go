package managercontrol

import (
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/managerdiscovery"
	"github.com/pilat/coagent/internal/sessionbus"
)

type service struct {
	backend       Backend
	store         Store
	pipelines     PipelineReader
	runs          RunReader
	environments  environment.Service
	bus           *sessionbus.Bus
	discovery     *managerdiscovery.Service
	configuration *configapply.Service
	sshNames      []controllerapi.SSHNameInfo
}
