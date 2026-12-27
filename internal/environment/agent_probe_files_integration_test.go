//go:build integration && linux

package environment

import (
	"net"
	"os"
	"time"
)

func probeAgentFiles(request agentProbeRequest, report *agentProbeReport) {
	for _, path := range request.ReadPaths {
		value, err := os.ReadFile(path)
		if err != nil {
			report.Reads[path] = probeError(err)
		} else {
			report.Reads[path] = string(value)
		}
	}

	for _, path := range request.WritePaths {
		report.Writes[path] = probeError(os.WriteFile(path, []byte("agent write"), 0o600))
	}

	for _, path := range request.Directories {
		entries, err := os.ReadDir(path)
		report.DirectoryErrors[path] = probeError(err)
		for _, entry := range entries {
			report.Directories[path] = append(report.Directories[path], entry.Name())
		}
	}

	for _, path := range request.Sockets {
		connection, err := net.DialTimeout("unix", path, time.Second)
		report.Connections[path] = err == nil
		if connection != nil {
			_ = connection.Close()
		}
	}
}
