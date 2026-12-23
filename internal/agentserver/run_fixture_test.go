package agentserver

func endRun(server *Server, sessionID int64) {
	server.runMu.Lock()
	defer server.runMu.Unlock()

	if run := server.runs[sessionID]; run != nil && run.control != nil {
		closeModels(run.choices)
	}
	server.closeRun(sessionID)
}
