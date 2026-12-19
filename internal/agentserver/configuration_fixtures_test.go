package agentserver

import (
	"context"

	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolConfiguration struct {
	read       string
	edit       sessionwire.ConfigEdit
	results    []sessionwire.SearchResult
	err        error
	calls      int
	caller     int64
	document   string
	query      string
	maxResults int
}

func (o *protocolConfiguration) Read() (string, error) {
	o.calls++

	return o.read, o.err
}

func (o *protocolConfiguration) Edit(
	_ context.Context,
	sessionID int64,
	document string,
) (sessionwire.ConfigEdit, error) {
	o.calls++
	o.caller = sessionID
	o.document = document

	return o.edit, o.err
}

func (o *protocolConfiguration) Search(
	_ context.Context,
	query string,
	maxResults int,
) ([]sessionwire.SearchResult, error) {
	o.calls++
	o.query = query
	o.maxResults = maxResults

	return o.results, o.err
}

func configurationProtocolServer(owner *protocolConfiguration) *Server {
	store := &protocolStore{sessions: map[int64]*sessionwire.SessionRecord{
		2: {ID: 2},
		3: {ID: 3, ParentID: 2, RootID: 2},
		9: {ID: 9},
	}}

	return New(store, nil, nil, nil, nil, nil, nil, nil, nil, owner, owner, nil)
}
