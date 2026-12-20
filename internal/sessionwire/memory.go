package sessionwire

import "fmt"

const (
	// MemoryMaxCount bounds the curated memories saved for one project.
	MemoryMaxCount = 50
	// MemoryMaxTextLen bounds a curated memory's text in bytes.
	MemoryMaxTextLen = 200
)

// Memory is a curated entry without its storage metadata.
type Memory struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// MemoryLengthRefusalText keeps the tool and ledger's text-length refusal identical.
func MemoryLengthRefusalText(length int) string {
	return fmt.Sprintf("Text too long (%d chars, max %d). Please shorten it.", length, MemoryMaxTextLen)
}

// MemoryCountRefusalText keeps the tool and ledger's project-limit refusal identical.
func MemoryCountRefusalText(count int) string {
	return fmt.Sprintf("Memory limit reached (%d/%d). Consider consolidating related memories. "+
		"Ask the user before modifying existing memories.", count, MemoryMaxCount)
}
