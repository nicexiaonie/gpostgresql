## Purpose

提供 GORM 原生访问、常用 CRUD、链式 QueryBuilder、上下文、会话、作用域能力，并明确动态标识符的安全边界，避免把值参数化误认为标识符安全。

## ADDED Requirements

### Requirement: GORM 原生访问

系统 SHALL 暴露底层 `*gorm.DB`，使调用方能够使用 GORM 全部能力，封装层不得限制高级用法。

#### Scenario: 获取原生 DB

- **WHEN** 调用原生访问入口
- **THEN** 返回底层 `*gorm.DB` 且其会话状态独立于封装层链式状态

### Requirement: 常用 CRUD 透传

系统 SHALL 提供创建、批量创建、保存、查询单条、查询列表、更新、删除等常用操作入口，行为与对应 GORM 操作一致。

#### Scenario: 创建与查询

- **WHEN** 创建一条记录后查询
- **THEN** 查询返回的记录与创建值一致

#### Scenario: 批量创建

- **WHEN** 批量创建多条记录
- **THEN** 所有记录被持久化且影响行数正确

### Requirement: 链式 QueryBuilder

系统 SHALL 提供可链式的 QueryBuilder，支持条件、排序、分组、聚合、分页、字段选择、预加载、去重、子句和锁。链式方法 SHALL 返回同一构建器实例以便连续调用。系统 SHALL 提供 Clone 方法生成独立会话状态的构建器副本。

#### Scenario: 链式条件与分页

- **WHEN** 连续调用 Where、Order、Limit、Offset
- **THEN** 最终查询按所有条件执行且结果正确

#### Scenario: 克隆独立性

- **WHEN** 对构建器调用 Clone 后在副本上追加条件
- **THEN** 原构建器查询结果不受副本追加条件影响

### Requirement: 动态标识符安全边界

系统 SHALL 明确区分值参数与标识符。接收动态列名、表名、排序字段或联表条件的方法 SHALL 仅作为受控标识符入口，文档 SHALL 声明这些方法不接受不可信输入。值 SHALL 始终通过参数化绑定，标识符 SHALL 不通过值占位符拼接。

#### Scenario: 值参数化

- **WHEN** 条件值包含 SQL 特殊字符
- **THEN** 值通过参数化绑定，不被拼入 SQL 文本

#### Scenario: 标识符入口声明

- **WHEN** 查阅动态排序或联表方法文档
- **THEN** 文档明确声明该方法仅接受可信标识符，不接受不可信输入

### Requirement: 上下文、会话与作用域

系统 SHALL 支持传递 context、创建会话和应用作用域，且这些能力在客户端、默认客户端和 QueryBuilder 上均可使用。

#### Scenario: 上下文传递

- **WHEN** 携带超时 context 执行查询
- **THEN** 超时后查询被取消并返回上下文错误

#### Scenario: 作用域复用

- **WHEN** 定义作用域并在多次查询中应用
- **THEN** 每次查询都包含该作用域条件
