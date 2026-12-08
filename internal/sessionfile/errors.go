package sessionfile

import "errors"

// ErrChanged reports a sent copy whose type, size or resolved path no longer matches its row.
var ErrChanged = errors.New("sent file has changed on disk")
