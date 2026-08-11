## Why

当前仓库尚无 PostgreSQL 工具实现，而参考项目 `grds` 已验证了默认客户端、链式查询和数据库模型生成器相结合的易用体验。需要在保留这种使用习惯的同时，按 PostgreSQL 的连接、Schema、类型系统和元数据语义重新设计底层，并通过测试避免复制参考实现中已发现的并发、日志和文档一致性问题。

## What Changes

- 新建基于 GORM PostgreSQL 驱动的配置与客户端能力，提供默认 Client 和独立 Client 两种入口。
- 提供连接池管理、生命周期、健康检查、连接状态和可配置日志能力，确保慢查询阈值实际生效。
- 提供常用 CRUD、链式 QueryBuilder、原生 GORM 访问、上下文、会话和作用域能力。
- 提供自动事务、手动事务、隔离级别、只读事务和保存点能力。
- 暴露 GORM Migrator，并支持 GORM 插件和生命周期回调。
- 新建 PostgreSQL 模型生成器及 CLI，支持 Schema、表筛选、单文件或分文件输出、标签风格和自定义类型映射。
- 模型生成器识别 PostgreSQL 的 UUID、JSON/JSONB、数组、numeric、timestamp/timestamptz、enum/自定义类型、identity/sequence、注释和复合主键。
- 生成结果采用稳定排序和原子写入，生成失败不得破坏已有输出。
- 明确动态列名、表名、排序及联表条件只能通过受控标识符入口使用，避免把值参数化误认为标识符安全。
- 建立单元测试和 PostgreSQL 集成测试，验证公开行为和方言语义。
- 首期不包含自动读写分离、多租户路由、版本化迁移系统和自动事务冲突重试。

## Capabilities

### New Capabilities

- `postgresql-client`: PostgreSQL 配置、DSN、客户端生命周期、默认客户端、连接池、健康检查、日志、插件和回调。
- `gorm-data-access`: GORM 原生访问、常用 CRUD、QueryBuilder、上下文、会话、作用域及动态标识符安全边界。
- `transaction-and-migration`: PostgreSQL 事务控制、保存点、隔离选项及 GORM Migrator 访问。
- `postgresql-model-generator`: PostgreSQL Schema 元数据发现、类型映射、模型渲染、稳定及原子输出。
- `model-generator-cli`: 通过命令行参数及 YAML/JSON 配置运行模型生成器。

### Modified Capabilities

无。

## Impact

- 新增 Go 模块及 GORM、PostgreSQL 驱动、配置解析等依赖。
- 新增公开 Go 包 API、模型生成 API 和命令行程序。
- 新增 PostgreSQL 元数据查询、类型映射及输出文件处理逻辑。
- 新增单元测试和需要 PostgreSQL 实例的集成测试入口。
- 不改变外部现有 API，因为当前仓库尚无实现。
