package configops

import "errors"

var (
	errAPIShape = errors.New("api is not a block mapping coagent can edit in place; " +
		"rewrite api in block style and rerun")
	errAPIDrift = errors.New("the edit would change more than the api client; " +
		"rewrite api in block style and rerun")
	errAPIEmptyListen = errors.New("api.listen is present but empty; " +
		"set it to a loopback address such as 127.0.0.1:7878 or delete the line, then rerun")
)
