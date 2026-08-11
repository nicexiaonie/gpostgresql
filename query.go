package gpostgresql

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QueryBuilder 包装独立的 GORM 查询会话。
type QueryBuilder struct {
	db *gorm.DB
}

func newQueryBuilder(db *gorm.DB) *QueryBuilder {
	return &QueryBuilder{db: db.Session(&gorm.Session{})}
}

func (c *Client) Query() (*QueryBuilder, error) {
	db, err := c.DB()
	if err != nil {
		return nil, err
	}
	return newQueryBuilder(db), nil
}

func Query() *QueryBuilder { return MustDefault().MustQuery() }

func (c *Client) MustQuery() *QueryBuilder {
	query, err := c.Query()
	if err != nil {
		panic(err)
	}
	return query
}

// Clone 返回查询状态独立的副本。
func (q *QueryBuilder) Clone() *QueryBuilder {
	return newQueryBuilder(q.db.Session(&gorm.Session{NewDB: false}))
}

func (q *QueryBuilder) DB() *gorm.DB { return q.db.Session(&gorm.Session{}) }
func (q *QueryBuilder) Where(query any, args ...any) *QueryBuilder {
	q.db = q.db.Where(query, args...)
	return q
}
func (q *QueryBuilder) Not(query any, args ...any) *QueryBuilder {
	q.db = q.db.Not(query, args...)
	return q
}
func (q *QueryBuilder) Or(query any, args ...any) *QueryBuilder {
	q.db = q.db.Or(query, args...)
	return q
}
func (q *QueryBuilder) WhereMap(values map[string]any) *QueryBuilder { return q.Where(values) }
func (q *QueryBuilder) WhereStruct(value any) *QueryBuilder          { return q.Where(value) }

// 以下 Where 系列便捷方法接收的 column 参数仅作为受控标识符入口，
// 调用方 SHALL 传入可信列名，不得直接接受外部不可信输入；值参数通过参数化绑定。
func (q *QueryBuilder) WhereIn(column string, values any) *QueryBuilder {
	return q.Where(column+" IN ?", values)
}
func (q *QueryBuilder) WhereNotIn(column string, values any) *QueryBuilder {
	return q.Where(column+" NOT IN ?", values)
}
func (q *QueryBuilder) WhereBetween(column string, from, to any) *QueryBuilder {
	return q.Where(column+" BETWEEN ? AND ?", from, to)
}
func (q *QueryBuilder) WhereNull(column string) *QueryBuilder { return q.Where(column + " IS NULL") }
func (q *QueryBuilder) WhereNotNull(column string) *QueryBuilder {
	return q.Where(column + " IS NOT NULL")
}
func (q *QueryBuilder) WhereLike(column, pattern string) *QueryBuilder {
	return q.Where(column+" LIKE ?", pattern)
}

// Order 仅接受受信任的排序表达式，不得传入不可信输入。
func (q *QueryBuilder) Order(value any) *QueryBuilder { q.db = q.db.Order(value); return q }

// Group 仅接受受信任的列或表达式，不得传入不可信输入。
func (q *QueryBuilder) Group(name string) *QueryBuilder { q.db = q.db.Group(name); return q }
func (q *QueryBuilder) Having(query any, args ...any) *QueryBuilder {
	q.db = q.db.Having(query, args...)
	return q
}
func (q *QueryBuilder) Limit(limit int) *QueryBuilder   { q.db = q.db.Limit(limit); return q }
func (q *QueryBuilder) Offset(offset int) *QueryBuilder { q.db = q.db.Offset(offset); return q }
func (q *QueryBuilder) Page(page, size int) *QueryBuilder {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 1
	}
	return q.Limit(size).Offset((page - 1) * size)
}

// Select 仅接受受信任的字段表达式；值参数应通过 args 绑定。
func (q *QueryBuilder) Select(query any, args ...any) *QueryBuilder {
	q.db = q.db.Select(query, args...)
	return q
}

// Omit 仅接受受信任的字段名，不得传入不可信输入。
func (q *QueryBuilder) Omit(columns ...string) *QueryBuilder { q.db = q.db.Omit(columns...); return q }
func (q *QueryBuilder) Preload(query string, args ...any) *QueryBuilder {
	q.db = q.db.Preload(query, args...)
	return q
}
func (q *QueryBuilder) Distinct(args ...any) *QueryBuilder { q.db = q.db.Distinct(args...); return q }
func (q *QueryBuilder) Clauses(conditions ...clause.Expression) *QueryBuilder {
	q.db = q.db.Clauses(conditions...)
	return q
}

// validLockStrengths 是 PostgreSQL FOR 锁子句支持的锁强度枚举。
var validLockStrengths = map[string]struct{}{
	"UPDATE":        {},
	"NO KEY UPDATE": {},
	"SHARE":         {},
	"KEY SHARE":     {},
}

// Lock 仅接受 PostgreSQL 支持的锁强度枚举值，不得传入不可信输入。
// 如需更细粒度控制（OF table、SKIP LOCKED、NOWAIT），请使用 Clauses 传入 clause.Locking。
func (q *QueryBuilder) Lock(strength string) *QueryBuilder {
	if _, ok := validLockStrengths[strength]; !ok {
		q.db = q.db.Session(&gorm.Session{})
		q.db.AddError(fmt.Errorf("gpostgresql: unsupported lock strength %q", strength))
		return q
	}
	q.db = q.db.Clauses(clause.Locking{Strength: strength})
	return q
}
func (q *QueryBuilder) WithContext(ctx context.Context) *QueryBuilder {
	q.db = q.db.WithContext(ctx)
	return q
}
func (q *QueryBuilder) Session(config *gorm.Session) *QueryBuilder {
	q.db = q.db.Session(config)
	return q
}
func (q *QueryBuilder) Scopes(funcs ...func(*gorm.DB) *gorm.DB) *QueryBuilder {
	q.db = q.db.Scopes(funcs...)
	return q
}
func (q *QueryBuilder) Debug() *QueryBuilder { q.db = q.db.Debug(); return q }

// Table 仅接受受信任的表名，不得传入不可信输入。
func (q *QueryBuilder) Table(name string, args ...any) *QueryBuilder {
	q.db = q.db.Table(name, args...)
	return q
}
func (q *QueryBuilder) Model(value any) *QueryBuilder { q.db = q.db.Model(value); return q }

// Joins 仅接受受信任的联表表达式；值参数应通过 args 绑定。
func (q *QueryBuilder) Joins(query string, args ...any) *QueryBuilder {
	q.db = q.db.Joins(query, args...)
	return q
}

func (q *QueryBuilder) Create(value any) *gorm.DB { return q.db.Create(value) }
func (q *QueryBuilder) CreateInBatches(value any, batchSize int) *gorm.DB {
	return q.db.CreateInBatches(value, batchSize)
}
func (q *QueryBuilder) Save(value any) *gorm.DB                  { return q.db.Save(value) }
func (q *QueryBuilder) First(dest any, conds ...any) *gorm.DB    { return q.db.First(dest, conds...) }
func (q *QueryBuilder) Find(dest any, conds ...any) *gorm.DB     { return q.db.Find(dest, conds...) }
func (q *QueryBuilder) Scan(dest any) *gorm.DB                   { return q.db.Scan(dest) }
func (q *QueryBuilder) Count(count *int64) *gorm.DB              { return q.db.Count(count) }
func (q *QueryBuilder) Updates(values any) *gorm.DB              { return q.db.Updates(values) }
func (q *QueryBuilder) Update(column string, value any) *gorm.DB { return q.db.Update(column, value) }
func (q *QueryBuilder) Delete(value any, conds ...any) *gorm.DB  { return q.db.Delete(value, conds...) }
func (q *QueryBuilder) Raw(sql string, values ...any) *QueryBuilder {
	q.db = q.db.Raw(sql, values...)
	return q
}
func (q *QueryBuilder) Exec(sql string, values ...any) *gorm.DB { return q.db.Exec(sql, values...) }

func (c *Client) Create(value any) *gorm.DB { return c.MustQuery().Create(value) }
func (c *Client) CreateInBatches(value any, batchSize int) *gorm.DB {
	return c.MustQuery().CreateInBatches(value, batchSize)
}
func (c *Client) Save(value any) *gorm.DB               { return c.MustQuery().Save(value) }
func (c *Client) First(dest any, conds ...any) *gorm.DB { return c.MustQuery().First(dest, conds...) }
func (c *Client) Find(dest any, conds ...any) *gorm.DB  { return c.MustQuery().Find(dest, conds...) }
func (c *Client) Updates(model, values any) *gorm.DB {
	return c.MustQuery().Model(model).Updates(values)
}
func (c *Client) Delete(value any, conds ...any) *gorm.DB {
	return c.MustQuery().Delete(value, conds...)
}
func (c *Client) Raw(sql string, values ...any) *QueryBuilder {
	return c.MustQuery().Raw(sql, values...)
}
func (c *Client) Exec(sql string, values ...any) *gorm.DB { return c.MustQuery().Exec(sql, values...) }
func (c *Client) Table(name string, args ...any) *QueryBuilder {
	return c.MustQuery().Table(name, args...)
}
func (c *Client) Model(value any) *QueryBuilder { return c.MustQuery().Model(value) }
func (c *Client) WithContext(ctx context.Context) *QueryBuilder {
	return c.MustQuery().WithContext(ctx)
}
func (c *Client) Session(config *gorm.Session) *QueryBuilder { return c.MustQuery().Session(config) }
func (c *Client) Scopes(funcs ...func(*gorm.DB) *gorm.DB) *QueryBuilder {
	return c.MustQuery().Scopes(funcs...)
}
func (c *Client) Debug() *QueryBuilder { return c.MustQuery().Debug() }

func Create(value any) *gorm.DB { return MustDefault().Create(value) }
func CreateInBatches(value any, batchSize int) *gorm.DB {
	return MustDefault().CreateInBatches(value, batchSize)
}
func Save(value any) *gorm.DB                               { return MustDefault().Save(value) }
func First(dest any, conds ...any) *gorm.DB                 { return MustDefault().First(dest, conds...) }
func Find(dest any, conds ...any) *gorm.DB                  { return MustDefault().Find(dest, conds...) }
func Updates(model, values any) *gorm.DB                    { return MustDefault().Updates(model, values) }
func Delete(value any, conds ...any) *gorm.DB               { return MustDefault().Delete(value, conds...) }
func Raw(sql string, values ...any) *QueryBuilder           { return MustDefault().Raw(sql, values...) }
func Exec(sql string, values ...any) *gorm.DB               { return MustDefault().Exec(sql, values...) }
func Table(name string, args ...any) *QueryBuilder          { return MustDefault().Table(name, args...) }
func Model(value any) *QueryBuilder                         { return MustDefault().Model(value) }
func WithContext(ctx context.Context) *QueryBuilder         { return MustDefault().WithContext(ctx) }
func Session(config *gorm.Session) *QueryBuilder            { return MustDefault().Session(config) }
func Scopes(funcs ...func(*gorm.DB) *gorm.DB) *QueryBuilder { return MustDefault().Scopes(funcs...) }
func Debug() *QueryBuilder                                  { return MustDefault().Debug() }
