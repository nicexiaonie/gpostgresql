## Purpose

提供 PostgreSQL 事务控制、保存点、隔离级别选项、只读事务以及 GORM Migrator 访问能力。

## ADDED Requirements

### Requirement: 自动事务

系统 SHALL 提供自动事务入口，接受事务函数并按其返回值提交或回滚。事务函数返回错误时 SHALL 回滚，返回 nil 时 SHALL 提交。系统 SHALL 支持携带 context 的事务入口。

#### Scenario: 事务提交

- **WHEN** 事务函数返回 nil
- **THEN** 事务内所有操作被提交

#### Scenario: 事务回滚

- **WHEN** 事务函数返回错误
- **THEN** 事务内所有操作被回滚

### Requirement: 手动事务

系统 SHALL 提供手动开始、提交和回滚入口，供需要精细控制的调用方使用。

#### Scenario: 手动提交

- **WHEN** 开始事务后执行操作并手动提交
- **THEN** 操作被持久化

#### Scenario: 手动回滚

- **WHEN** 开始事务后执行操作并手动回滚
- **THEN** 操作不被持久化

### Requirement: 隔离级别与只读事务

系统 SHALL 支持 ReadCommitted、RepeatableRead、Serializable 隔离级别和只读事务选项，通过标准事务选项传递给底层。

#### Scenario: 指定隔离级别

- **WHEN** 以 Serializable 隔离级别开启事务
- **THEN** 事务以该隔离级别运行

#### Scenario: 只读事务

- **WHEN** 开启只读事务并尝试写操作
- **THEN** 写操作被数据库拒绝

### Requirement: 保存点

系统 SHALL 支持创建保存点和回滚到保存点，并提供带保存点的嵌套执行入口，回调失败时回滚到保存点并返回原错误。

#### Scenario: 保存点回滚

- **WHEN** 在事务中创建保存点，后续操作失败后回滚到保存点
- **THEN** 保存点之前的操作保留，保存点之后的操作被撤销

### Requirement: Migrator 访问

系统 SHALL 暴露 GORM Migrator 及 AutoMigrate 入口，具体迁移 SQL 由 GORM PostgreSQL 方言处理。

#### Scenario: 自动迁移

- **WHEN** 调用 AutoMigrate 传入结构体
- **THEN** 对应表结构被创建或更新且不报错
