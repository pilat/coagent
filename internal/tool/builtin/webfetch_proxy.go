package builtin

import (
	"bufio"
	"errors"
	"io"
	"net/http"
	"strings"
)

const maxWebFetchProxyReason = 1024

func webFetchProxyError(response *http.Response) error {
	switch response.StatusCode {
	case http.StatusForbidden, http.StatusBadGateway, http.StatusMisdirectedRequest, http.StatusMethodNotAllowed:
	default:
		return nil
	}

	line, _ := bufio.NewReader(io.LimitReader(response.Body, maxWebFetchProxyReason)).ReadString('\n')

	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "coagent: ") {
		return errors.New(line)
	}

	return nil
}
