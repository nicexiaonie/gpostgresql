## Purpose

提供基于 GORM PostgreSQL 驱动的配置、DSN 生成、客户端生命周期、默认客户端、连接池、健康检查、日志、插件和回调能力，作为工具库的运行时基础。

## ADDED Requirements

### Requirement: PostgreSQL 连接配置

系统 SHALL 提供 PostgreSQL 连接配置对象，包含主机、端口、用户名、密码、数据库名、SSL 模式、时区、search_path、application_name 和连接超时。系统 SHALL 为连接池提供最大空闲连接、最大打开连接、连接最大生存时间和连接最大空闲时间。系统 SHALL 为所有字段提供合理默认值，默认端口为 5432，默认 SSL 模式为 prefer。

#### Scenario: 使用默认配置连接

- **WHEN** 使用默认配置并仅覆盖主机、端口、用户名、密码和数据库名
- **THEN** 系统生成可用的 PostgreSQL DSN 并能成功建立连接

#### Scenario: 配置校验失败

- **WHEN** 配置中主机为空、端口超出 1-65535、用户名为空或数据库名为空
- **THEN** 系统返回明确的校验错误且不尝试连接

#### Scenario: 自定义 search_path

- **WHEN** 配置指定一个或多个 Schema 作为 search_path
- **THEN** 生成的 DSN 包含按指定顺序的 search_path 参数

### Requirement: DSN 生成

系统 SHALL 按 PostgreSQL key-value DSN 格式生成连接字符串，并正确拼接 sslmode、TimeZone、search_path、application_name、connect_timeout 等参数。系统 SHALL 对包含特殊字符的参数值进行转义。

#### Scenario: 生成 key-value DSN

- **WHEN** 调用 DSN 生成方法
- **THEN** 输出形如 `host=... port=... user=... password=... dbname=... sslmode=...` 的字符串

#### Scenario: 密码含特殊字符

- **WHEN** 密码包含空格或反斜杠
- **THEN** 生成的 DSN 中该值被正确转义，连接不因解析失败而报错

### Requirement: 独立客户端生命周期

系统 SHALL 提供独立客户端构造入口，按配置创建 GORM DB、配置连接池并返回客户端实例。客户端 SHALL 暴露底层 `*gorm.DB` 和 `*sql.DB` 访问入口。客户端的关闭操作 SHALL 幂等，重复关闭返回 nil 且不产生副作用。

#### Scenario: 创建并关闭客户端

- **WHEN** 使用合法配置创建客户端随后关闭
- **THEN** 客户端可用，关闭后再次关闭返回 nil

#### Scenario: 关闭后访问

- **WHEN** 客户端已关闭后调用需连接的操作
- **THEN** 系统返回表明客户端已关闭的错误

### Requirement: 默认客户端并发安全

系统 SHALL 提供包级默认客户端及其设置、获取入口。对默认客户端的设置和获取 SHALL 在并发调用下安全，不会出现竞态或部分写入。未初始化时获取默认客户端 SHALL 返回明确错误或按约定 panic，不得返回空指针供后续解引用。

#### Scenario: 并发设置默认客户端

- **WHEN** 多个 goroutine 同时设置默认客户端
- **THEN** 任一时刻获取到的客户端是某一完整写入结果，不存在部分写入

#### Scenario: 未初始化获取

- **WHEN** 默认客户端未初始化时获取
- **THEN** 系统返回明确错误或 panic，不返回可解引用的空指针

### Requirement: 连接池与健康检查

系统 SHALL 在客户端创建后应用连接池参数。系统 SHALL 提供 Ping 和健康检查能力，健康检查使用有限超时。系统 SHALL 提供连接池状态查询，返回 `sql.DBStats` 及可读格式。

#### Scenario: 应用连接池参数

- **WHEN** 创建客户端时指定连接池参数
- **THEN** 底层 `*sql.DB` 的连接池配置与指定值一致

#### Scenario: 健康检查超时

- **WHEN** 数据库不可达时调用健康检查
- **THEN** 操作在有限超时内返回错误而非无限等待

### Requirement: 日志与慢查询阈值

系统 SHALL 支持自定义 GORM logger 和日志级别。当未提供自定义 logger 时，系统 SHALL 使用包含慢查询阈值的默认 logger，慢查询阈值配置 SHALL 实际生效，超过阈值的查询被记录。

#### Scenario: 慢查询被记录

- **WHEN** 查询耗时超过配置的慢查询阈值
- **THEN** 该查询被 logger 记录为慢查询

#### Scenario: 自定义 logger 优先

- **WHEN** 配置同时提供自定义 logger 和日志级别
- **THEN** 系统使用自定义 logger

### Requirement: 插件与回调扩展

系统 SHALL 支持通过 GORM `Use` 注册插件，并支持在创建、更新、删除、查询、原生操作前后注册回调。回调注册入口的实际签名 SHALL 与对外文档一致。

#### Scenario: 注册插件

- **WHEN** 调用插件注册入口并传入合法 GORM 插件
- **THEN** 插件被成功注册且后续查询可用其能力

#### Scenario: 注册回调

- **WHEN** 在创建前后注册回调
- **THEN** 对应操作触发回调且签名与文档描述一致
