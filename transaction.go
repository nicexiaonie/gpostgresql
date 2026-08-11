package gpostgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sync"

	"gorm.io/gorm"
)

var savepointNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Transaction 在自动事务中执行回调。
func (c *Client) Transaction(fn func(*QueryBuilder) error, opts ...*sql.TxOptions) error {
	return c.TransactionContext(context.Background(), fn, opts...)
}

// TransactionContext 在带上下文的自动事务中执行回调。
func (c *Client) TransactionContext(ctx context.Context, fn func(*QueryBuilder) error, opts ...*sql.TxOptions) error {
	db, err := c.DB()
	if err != nil {
		return err
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(newQueryBuilder(tx))
	}, opts...)
}

// Tx 表示手动事务。Commit 与 Rollback 在并发调用下安全，
// 通过 mu 保证状态转换一次性完成。
type Tx struct {
	mu   sync.Mutex
	db   *gorm.DB
	done bool
}

func (c *Client) Begin(opts ...*sql.TxOptions) (*Tx, error) {
	return c.BeginContext(context.Background(), opts...)
}

func (c *Client) BeginContext(ctx context.Context, opts ...*sql.TxOptions) (*Tx, error) {
	db, err := c.DB()
	if err != nil {
		return nil, err
	}
	tx := db.WithContext(ctx).Begin(opts...)
	if tx.Error != nil {
		return nil, tx.Error
	}
	return &Tx{db: tx}, nil
}

func (tx *Tx) Query() *QueryBuilder { return newQueryBuilder(tx.db) }
func (tx *Tx) DB() *gorm.DB         { return tx.db.Session(&gorm.Session{}) }

func (tx *Tx) Commit() error {
	if tx == nil {
		return sql.ErrTxDone
	}
	tx.mu.Lock()
	if tx.done {
		tx.mu.Unlock()
		return sql.ErrTxDone
	}
	tx.done = true
	tx.mu.Unlock()
	return tx.db.Commit().Error
}

func (tx *Tx) Rollback() error {
	if tx == nil {
		return sql.ErrTxDone
	}
	tx.mu.Lock()
	if tx.done {
		tx.mu.Unlock()
		return sql.ErrTxDone
	}
	tx.done = true
	tx.mu.Unlock()
	return tx.db.Rollback().Error
}

// SavePoint 仅接受受信任且符合 PostgreSQL 标识符格式的保存点名。
func (tx *Tx) SavePoint(name string) error {
	if tx == nil || tx.done {
		return sql.ErrTxDone
	}
	if !savepointNamePattern.MatchString(name) {
		return fmt.Errorf("invalid savepoint name: %q", name)
	}
	return tx.db.SavePoint(name).Error
}

func (tx *Tx) RollbackTo(name string) error {
	if tx == nil || tx.done {
		return sql.ErrTxDone
	}
	if !savepointNamePattern.MatchString(name) {
		return fmt.Errorf("invalid savepoint name: %q", name)
	}
	return tx.db.RollbackTo(name).Error
}

// WithSavePoint 执行嵌套操作，失败时回滚到保存点并返回原错误。
func (tx *Tx) WithSavePoint(name string, fn func(*QueryBuilder) error) error {
	if err := tx.SavePoint(name); err != nil {
		return err
	}
	if err := fn(tx.Query()); err != nil {
		rollbackErr := tx.RollbackTo(name)
		if rollbackErr != nil {
			return errors.Join(err, rollbackErr)
		}
		return err
	}
	return nil
}

func (c *Client) Migrator() (gorm.Migrator, error) {
	db, err := c.DB()
	if err != nil {
		return nil, err
	}
	return db.Migrator(), nil
}

func (c *Client) AutoMigrate(dst ...any) error {
	db, err := c.DB()
	if err != nil {
		return err
	}
	return db.AutoMigrate(dst...)
}

func Transaction(fn func(*QueryBuilder) error, opts ...*sql.TxOptions) error {
	return MustDefault().Transaction(fn, opts...)
}
func TransactionContext(ctx context.Context, fn func(*QueryBuilder) error, opts ...*sql.TxOptions) error {
	return MustDefault().TransactionContext(ctx, fn, opts...)
}
func Begin(opts ...*sql.TxOptions) (*Tx, error) { return MustDefault().Begin(opts...) }
func BeginContext(ctx context.Context, opts ...*sql.TxOptions) (*Tx, error) {
	return MustDefault().BeginContext(ctx, opts...)
}
func Migrator() gorm.Migrator {
	migrator, err := MustDefault().Migrator()
	if err != nil {
		panic(err)
	}
	return migrator
}
func AutoMigrate(dst ...any) error { return MustDefault().AutoMigrate(dst...) }
