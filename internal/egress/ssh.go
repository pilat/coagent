package egress

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
)

// openSSH hands the connection to the boxes' SSH server. No address is dialled here, so no rule about them is lifted.
func (p *Proxy) openSSH(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Hostname()

	if err := p.ssh.Check(name, r.URL.Port()); err != nil {
		http.Error(w, "coagent: "+err.Error(), http.StatusForbidden)

		return
	}

	client, err := hijack(w)
	if err != nil {
		logger.Ctx(r.Context()).Named("egress.ssh").Debug("handoff_failed", zap.Error(err))

		return
	}

	ctx := logger.ToContext(r.Context(), logger.Ctx(r.Context()).With(client.tree.holder...))
	p.ssh.Serve(ctx, client, name)
}
