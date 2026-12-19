package agentserver

func endRun(server *Server, sessionID int64) {
	server.runMu.Lock()
	defer server.runMu.Unlock()

	server.closeRun(sessionID)
}
