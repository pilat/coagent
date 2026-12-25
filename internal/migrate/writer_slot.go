package migrate

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
)

var (
	_ driver.Connector = (*writerConnector)(nil)
	_ sqliteConn       = (*writerConn)(nil)
	_ driver.Tx        = (*writerTx)(nil)
)

// Keep the driver's context and lifecycle interfaces so database/sql preserves
// cancellation and connection validation.
type sqliteConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

// SQLite's busy wait polls; a channel hands the slot straight to the first
// waiting writer instead of letting the writer that just committed overtake.
type writerConnector struct {
	driver.Connector

	slot chan struct{}
}

type writerConn struct {
	sqliteConn

	slot chan struct{}
	inTx bool
}

type writerTx struct {
	tx   driver.Tx
	conn *writerConn
}

func newWriterConnector(base driver.Connector) *writerConnector {
	return &writerConnector{
		Connector: base,
		slot:      make(chan struct{}, 1),
	}
}

func (c *writerConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect sqlite: %w", err)
	}

	base, ok := conn.(sqliteConn)
	if !ok {
		_ = conn.Close() // cleanup
		return nil, errors.New("sqlite connection lacks a required driver interface")
	}

	return &writerConn{
		sqliteConn: base,
		slot:       c.slot,
	}, nil
}

func (c *writerConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if err := c.acquire(ctx); err != nil {
		return nil, err
	}

	tx, err := c.sqliteConn.BeginTx(ctx, opts)
	if err != nil {
		c.release()
		return nil, fmt.Errorf("begin transaction: %w", err)
	}

	c.inTx = true

	return &writerTx{
		tx:   tx,
		conn: c,
	}, nil
}

func (c *writerConn) ExecContext(
	ctx context.Context,
	query string,
	args []driver.NamedValue,
) (driver.Result, error) {
	if !c.inTx {
		if err := c.acquire(ctx); err != nil {
			return nil, err
		}
		defer c.release()
	}

	result, err := c.sqliteConn.ExecContext(ctx, query, args)
	if err != nil {
		return nil, fmt.Errorf("execute statement: %w", err)
	}

	return result, nil
}

func (t *writerTx) Commit() error {
	defer t.end()

	if err := t.tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func (t *writerTx) Rollback() error {
	defer t.end()

	if err := t.tx.Rollback(); err != nil {
		return fmt.Errorf("roll back transaction: %w", err)
	}

	return nil
}

func (c *writerConn) acquire(ctx context.Context) error {
	select {
	case c.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the writer slot: %w", ctx.Err())
	}
}

func (c *writerConn) release() {
	<-c.slot
}

func (t *writerTx) end() {
	t.conn.inTx = false
	t.conn.release()
}
