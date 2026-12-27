package agentclient

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadLedgerPath_PreservesValidPathsAndSeparatesInvalidBytes(t *testing.T) {
	t.Parallel()

	valid := "/p/file\uFFFD"
	assert.Equal(t, valid, readLedgerPath(valid))
	assert.Equal(t, strconv.Quote("/p/file\xff"), readLedgerPath("/p/file\xff"))
	assert.NotEqual(t, readLedgerPath(valid), readLedgerPath("/p/file\xff"))
	assert.NotEqual(t, readLedgerPath("/p/file\xfe"), readLedgerPath("/p/file\xff"))
}
