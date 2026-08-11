package gpostgresql

import "gorm.io/gorm"

// Use 注册 GORM 插件。
func (c *Client) Use(plugin gorm.Plugin) error {
	db, err := c.DB()
	if err != nil {
		return err
	}
	return db.Use(plugin)
}

func Use(plugin gorm.Plugin) error { return MustDefault().Use(plugin) }

type Callback func(*gorm.DB)

type callbackRegistrar struct {
	before func(string, func(*gorm.DB)) error
	after  func(string, func(*gorm.DB)) error
}

func (c *Client) callbackDB() (*gorm.DB, error) { return c.DB() }

func (c *Client) RegisterBeforeCreate(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Create().Before("gorm:create").Register(name, callback)
}
func (c *Client) RegisterAfterCreate(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Create().After("gorm:create").Register(name, callback)
}
func (c *Client) RegisterBeforeUpdate(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Update().Before("gorm:update").Register(name, callback)
}
func (c *Client) RegisterAfterUpdate(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Update().After("gorm:update").Register(name, callback)
}
func (c *Client) RegisterBeforeDelete(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Delete().Before("gorm:delete").Register(name, callback)
}
func (c *Client) RegisterAfterDelete(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Delete().After("gorm:delete").Register(name, callback)
}
func (c *Client) RegisterBeforeQuery(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Query().Before("gorm:query").Register(name, callback)
}
func (c *Client) RegisterAfterQuery(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Query().After("gorm:query").Register(name, callback)
}
func (c *Client) RegisterBeforeRow(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Row().Before("gorm:row").Register(name, callback)
}
func (c *Client) RegisterAfterRow(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Row().After("gorm:row").Register(name, callback)
}
func (c *Client) RegisterBeforeRaw(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Raw().Before("gorm:raw").Register(name, callback)
}
func (c *Client) RegisterAfterRaw(name string, callback Callback) error {
	db, err := c.callbackDB()
	if err != nil {
		return err
	}
	return db.Callback().Raw().After("gorm:raw").Register(name, callback)
}

func RegisterBeforeCreate(name string, callback Callback) error {
	return MustDefault().RegisterBeforeCreate(name, callback)
}
func RegisterAfterCreate(name string, callback Callback) error {
	return MustDefault().RegisterAfterCreate(name, callback)
}
func RegisterBeforeUpdate(name string, callback Callback) error {
	return MustDefault().RegisterBeforeUpdate(name, callback)
}
func RegisterAfterUpdate(name string, callback Callback) error {
	return MustDefault().RegisterAfterUpdate(name, callback)
}
func RegisterBeforeDelete(name string, callback Callback) error {
	return MustDefault().RegisterBeforeDelete(name, callback)
}
func RegisterAfterDelete(name string, callback Callback) error {
	return MustDefault().RegisterAfterDelete(name, callback)
}
func RegisterBeforeQuery(name string, callback Callback) error {
	return MustDefault().RegisterBeforeQuery(name, callback)
}
func RegisterAfterQuery(name string, callback Callback) error {
	return MustDefault().RegisterAfterQuery(name, callback)
}
func RegisterBeforeRow(name string, callback Callback) error {
	return MustDefault().RegisterBeforeRow(name, callback)
}
func RegisterAfterRow(name string, callback Callback) error {
	return MustDefault().RegisterAfterRow(name, callback)
}
func RegisterBeforeRaw(name string, callback Callback) error {
	return MustDefault().RegisterBeforeRaw(name, callback)
}
func RegisterAfterRaw(name string, callback Callback) error {
	return MustDefault().RegisterAfterRaw(name, callback)
}
