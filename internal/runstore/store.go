package runstore

import (
	"database/sql"

	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/sessionstore"
)

// Store owns runs and the executions of their blocks.
// Roots of AI blocks are written through the session store within the same transaction.
type Store struct {
	db       *sql.DB
	sessions *sessionstore.Store
	settle   pipelinestore.SettleModel
}

type rowScanner interface {
	Scan(dest ...any) error
}

// NewStore takes the rule by which a block's model is settled when the block starts.
func NewStore(db *sql.DB, sessions *sessionstore.Store, settle pipelinestore.SettleModel) *Store {
	return &Store{db: db, sessions: sessions, settle: settle}
}
