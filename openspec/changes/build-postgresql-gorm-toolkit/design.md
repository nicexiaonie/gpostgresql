## Context

当前仓库无任何 Go 实现，参考项目 `grds` 基于 GORM v2 与 MySQL 驱动，提供了默认客户端、独立客户端、链式 QueryBuilder、事务、Migrator、插件回调和 MySQL 模型生成器。探索发现 `grds` 存在若干缺口：默认客户端替换无同步、慢查询阈值未接入、回调文档签名与源码不一致、动态标识符直接拼接、无任何测试。本设计保留 `grds` 的产品形态与 API 习惯，底层按 PostgreSQL 语义重新实现，并在上述缺口处修正。动机见 proposal.md - Why。

## Goals / Non-Goals

**Goals:**

- 保持与 `grds` 相近的使用习惯：默认客户端快捷入口、独立客户端、链式查询、事务、Migrator、插件回调、模型生成器及 CLI。
- 按 PostgreSQL 方言正确处理连接、Schema、类型和元数据。
- 修正 `grds` 已知缺口：默认客户端并发安全、慢查询阈值生效、文档与签名一致、动态标识符安全边界、生成结果稳定且原子写入。
- 提供单元测试与 PostgreSQL 集成测试。

**Non-Goals:**

- 不实现自动读写分离、多租户路由、版本化迁移系统、自动事务冲突重试。
- 不追求与 `grds` 逐接口签名完全一致，以 PostgreSQL 正确性优先。
- 不内建连接重试、熔断或周期性健康巡检。

## Decisions

### 决策一：驱动与 DSN

选用 `gorm.io/driver/postgres`，底层基于 `pgx`。DSN 采用 PostgreSQL key-value 格式，由配置对象生成，拼接 sslmode、TimeZone、search_path、application_name、connect_timeout 等。对含特殊字符的值进行转义。

- 备选：URL DSN（`postgres://...`）。未选，因为 key-value 格式对 search_path 等多值参数更直观，且与 `pgx` 默认解析一致。
- 备选：同时支持两种格式。未选首期，避免双解析路径带来的测试负担，可后续扩展。

### 决策二：默认客户端并发安全

默认客户端采用 `sync.RWMutex` 保护读写，设置时整体写入，获取时读锁返回。未初始化时获取返回明确错误（而非 panic），便于调用方处理；另提供 Must 版本供愿意 panic 的调用方使用。

- 备选：沿用 `grds` 的无锁直接赋值。未选，因为存在竞态。
- 备选：`sync.Once` 初始化。未选，因为默认客户端支持替换，不止初始化一次。

### 决策三：慢查询阈值接入

默认 logger 构造时显式传入 `SlowThreshold`，使用 `logger.Default.LogMode(level).SlowThreshold(threshold)` 或等价构造，确保配置生效。自定义 logger 优先于默认 logger。

- 备选：仅暴露字段不接线（`grds` 现状）。未选，因为配置不生效是已知缺口。

### 决策四：动态标识符安全边界

QueryBuilder 中接收列名、表名、排序字段、联表条件的方法，文档与代码注释明确声明仅接受可信标识符，不接受不可信输入。值始终通过 GORM 参数化绑定。不引入标识符白名单校验逻辑，因为调用方场景可控，且白名单会引入额外复杂度。

- 备选：引入标识符转义函数。未选首期，因为 GORM 已对已知子句做方言处理，自行转义易与方言冲突；以声明边界为主。

### 决策五：模型生成器元数据查询

通过 `pg_catalog` 和 `information_schema` 查询元数据，覆盖表、列、主键、注释、默认值、类型、identity/sequence。支持指定一个或多个 Schema，默认 public。表和列按名称稳定排序。

- 备选：使用 `SHOW` 或 `\d` 类命令。未选，因为 PostgreSQL 无 MySQL 的 `SHOW FULL COLUMNS` 等价物，系统目录是稳定来源。

### 决策六：类型映射

内置 PostgreSQL 到 Go 类型映射表，覆盖 UUID、JSON/JSONB、数组、numeric、timestamp/timestamptz、enum、常见基础类型。支持配置覆盖。无法识别的用户自定义类型，先查配置映射，仍无则生成 `interface{}` 或可配置的回退类型，并在生成日志中标注，不直接报错中断。

- 备选：未知类型直接报错。未选，因为会阻断生成，违反"可编译"目标。

### 决策七：原子与稳定输出

生成内容先在内存中完整构造，再通过临时文件写入后原子重命名到目标路径，失败时不替换已有文件。表与列排序固定。生成的 Go 代码通过 `golang.org/x/tools/cmd/goimports` 或等价方式格式化，格式化失败则不写入。

- 备选：直接覆盖写。未选，因为失败会留下半成品。

### 决策八：测试策略

单元测试覆盖配置校验、DSN 生成与转义、类型映射、模型渲染、稳定排序，不依赖数据库。集成测试依赖真实或容器化 PostgreSQL，覆盖连接、连接池、CRUD、事务、保存点、Migrator、元数据发现和端到端生成，通过环境变量控制是否运行。

- 备选：仅用 sqlmock。未选，因为方言行为和元数据查询需要真实 PostgreSQL 验证。

## Risks / Trade-offs

- [PostgreSQL 版本差异] 元数据查询和 identity 行为在不同 PostgreSQL 版本可能有差异 -> 限定支持的最低版本并在集成测试中固定一个版本，文档声明。
- [自定义类型识别不全] 用户自定义类型、domain、复合类型组合复杂 -> 回退到可配置类型并标注，允许调用方通过类型映射补充，不试图穷举。
- [标识符注入风险] 声明边界而非强制校验，若调用方误用仍可能注入 -> 文档显式声明、示例引导，并在敏感方法命名或注释中提示。
- [集成测试依赖外部 PostgreSQL] CI 环境可能不便启动数据库 -> 通过环境变量跳过，单元测试不依赖外部。
- [生成器格式化依赖] 引入 goimports 等工具依赖 -> 可选依赖，缺失时退化为 `go fmt`，仍能产出可编译代码。

## Migration Plan

新仓库无现有实现，无需迁移。部署回滚即移除新增包与依赖。

## Open Questions

- 集成测试默认使用的 PostgreSQL 版本与连接方式（本地固定实例 vs 容器）需在实现阶段根据环境确定，不影响当前规格与任务分解。
