package pipelinestore

import "errors"

// errStaleRevision refuses a save that would overwrite somebody else's change.
var errStaleRevision = errors.New("the pipeline was changed after you opened it; load it again and repeat your change")
