# gpostgresql

基于 GORM v2 与 PostgreSQL 驱动的 Go 工具库，提供默认客户端、链式查询、事务控制、插件回调和数据库模型生成器，按 PostgreSQL 方言正确处理连接、Schema、类型与元数据。

## 特性

- 基于 `gorm.io/driver/postgres`（底层 pgx），key-value DSN 生成与特殊字符转义。
- 独立客户端与包级默认客户端两种入口，默认客户端并发安全。
- 连接池管理、幂等关闭、Ping、健康检查（有限超时）、连接状态与可读统计。
- 可配置 GORM logger 与慢查询阈值，阈值实际生效，自定义 logger 优先。
- 常用 CRUD 透传、链式 QueryBuilder、上下文、会话、作用域、Debug。
- 自动事务、手动事务、隔离级别、只读事务、保存点与带保存点嵌套执行。
- 暴露 GORM Migrator 与 AutoMigrate。
- GORM 插件 `Use` 注册与创建、更新、删除、查询、原生操作前后回调。
- PostgreSQL 模型生成器：系统目录元数据发现、内置类型映射、自定义覆盖、GORM/JSON 标签、单文件与分文件输出、稳定排序与原子写入。
- 命令行工具 `gpostgresql-gen`，支持参数与 YAML/JSON 配置，参数覆盖配置。
- 单元测试不依赖数据库；集成测试通过环境变量控制启用与连接。

## 安装

```bash
go get github.com/nicexiaonie/gpostgresql
```

要求 Go 1.22 及以上。

## 快速开始

```go
package main

import (
    "context"
    "fmt"

    "github.com/nicexiaonie/gpostgresql"
)

type User struct {
    ID   int64  `gorm:"primaryKey"`
    Name string
}

func main() {
    config := gpostgresql.DefaultConfig().
        WithHost("localhost").
        WithPort(5432).
        WithUser("postgres").
        WithPassword("secret").
        WithDatabase("app")

    client, err := gpostgresql.NewClient(config)
    if err != nil {
        panic(err)
    }
    defer client.Close()

    // 设置包级默认客户端，后续可用包级快捷函数。
    gpostgresql.SetDefault(client)

    if err := client.AutoMigrate(&User{}); err != nil {
        panic(err)
    }

    gpostgresql.Create(&User{Name: "alice"})

    var users []User
    gpostgresql.Find(&users)
    fmt.Println(users)

    if err := client.HealthCheck(context.Background()); err != nil {
        panic(err)
    }
}
```

## 配置参考

`Config` 结构字段与默认值：

| 字段 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| Host | string | `localhost` | 主机地址 |
| Port | int | `5432` | 端口，校验范围 1-65535 |
| User | string | - | 用户名，必填 |
| Password | string | - | 密码，含特殊字符自动转义 |
| Database | string | - | 数据库名，必填 |
| SSLMode | string | `prefer` | 可选 `disable`/`allow`/`prefer`/`require`/`verify-ca`/`verify-full` |
| Timezone | string | `UTC` | 会话时区 |
| SearchPath | []string | - | search_path，按顺序拼接 |
| ApplicationName | string | - | application_name |
| ConnectTimeout | time.Duration | `5s` | 连接超时，转换为 connect_timeout 秒 |
| HealthCheckTimeout | time.Duration | `5s` | 健康检查超时 |
| MaxIdleConns | int | `10` | 最大空闲连接 |
| MaxOpenConns | int | `100` | 最大打开连接 |
| ConnMaxLifetime | time.Duration | `1h` | 连接最大生存时间 |
| ConnMaxIdleTime | time.Duration | `10m` | 连接最大空闲时间 |
| SlowThreshold | time.Duration | `200ms` | 慢查询阈值 |
| LogLevel | logger.LogLevel | `Warn` | 默认 logger 日志级别 |
| Logger | logger.Interface | - | 自定义 logger，优先于默认 logger |

链式 setter：`WithHost`、`WithPort`、`WithUser`、`WithPassword`、`WithDatabase`、`WithSSLMode`、`WithTimezone`、`WithSearchPath`、`WithApplicationName`、`WithConnectTimeout`、`WithHealthCheckTimeout`、`WithPool(maxIdle, maxOpen)`、`WithConnMaxLifetime`、`WithConnMaxIdleTime`、`WithSlowThreshold`、`WithLogLevel`、`WithLogger`。

`Config.Clone()` 返回深拷贝。`Config.Validate()` 校验必填项与取值范围。`Config.DSN()` 生成 key-value 连接串，对包含空格、制表符、换行、回车等 ASCII 空白及反斜杠、单引号的值进行引号包裹与转义。

## 客户端

### 独立客户端

```go
client, err := gpostgresql.NewClient(config)
if err != nil {
    panic(err)
}
defer client.Close()
```

`NewClient` 接收 `*Config` 与可选的 `gorm.Option`，按配置创建 GORM DB 并应用连接池参数。客户端暴露：

- `DB() (*gorm.DB, error)` - 返回独立会话的底层 GORM DB。
- `SqlDB() (*sql.DB, error)` - 返回底层连接池。
- `Config() *Config` - 返回配置副本。
- `Close() error` - 幂等关闭，重复关闭返回 nil。
- `IsClosed() bool` - 是否已关闭。
- `Ping(ctx) error` - 探活。
- `HealthCheck(ctx) error` - 使用配置的 `HealthCheckTimeout` 探活。
- `Stats() (sql.DBStats, error)` - 连接池统计。
- `StatsMap() (map[string]any, error)` - 可读格式统计。

客户端关闭后再访问返回 `ErrClientClosed`。

### 默认客户端

```go
gpostgresql.SetDefault(client)

client, err := gpostgresql.GetDefault() // 未初始化返回 ErrDefaultClientNotSet
must := gpostgresql.MustDefault()        // 未初始化 panic

// 或一步完成：
client, err := gpostgresql.InitDefault(config)

// 关闭并清空默认客户端：
gpostgresql.CloseDefault()
```

默认客户端内部以 `sync.RWMutex` 保护，并发设置与获取安全，任一时刻获取到的是某一完整写入结果。

### 日志与慢查询

未提供自定义 `Logger` 时，`NewClient` 构造包含 `SlowThreshold` 的默认 logger，超过阈值的查询被记录为慢查询。提供自定义 `Logger` 时，自定义 logger 优先。

## 数据访问

### CRUD 透传

客户端与包级默认客户端均提供 `Create`、`CreateInBatches`、`Save`、`First`、`Find`、`Updates`、`Delete`、`Raw`、`Exec`、`Table`、`Model`、`WithContext`、`Session`、`Scopes`、`Debug` 透传方法，行为与对应 GORM 操作一致。

```go
gpostgresql.Create(&User{Name: "alice"})

var users []User
gpostgresql.Find(&users)

gpostgresql.CreateInBatches(&[]User{{Name: "a"}, {Name: "b"}}, 100)
```

### QueryBuilder

`QueryBuilder` 包装独立的 GORM 查询会话，链式方法返回同一构建器实例。

```go
query := client.MustQuery().
    Model(&User{}).
    Where("age > ?", 18).
    Order("id DESC").
    Page(2, 10)

var users []User
query.Find(&users)
```

支持的方法：`Where`、`Not`、`Or`、`Order`、`Group`、`Having`、`Limit`、`Offset`、`Page`、`Select`、`Omit`、`Preload`、`Distinct`、`Clauses`、`Lock`、`Joins`、`WithContext`、`Session`、`Scopes`、`Debug`、`Table`、`Model`、`Raw`，以及终结方法 `Create`、`CreateInBatches`、`Save`、`First`、`Find`、`Scan`、`Count`、`Updates`、`Update`、`Delete`、`Exec`。

`Clone()` 返回查询状态独立的副本，副本上追加条件不影响原构建器。

### Where 便捷方法

`WhereMap`、`WhereStruct`、`WhereIn`、`WhereNotIn`、`WhereBetween`、`WhereNull`、`WhereNotNull`、`WhereLike` 接收的列名仅作为受控标识符入口，值通过参数化绑定。

```go
query.WhereIn("status", []string{"active", "pending"}).
    WhereBetween("age", 18, 65).
    WhereNotNull("email")
```

### 分页

`Page(page, size)` 等价于 `Limit(size).Offset((page-1)*size)`，page 从 1 开始。

### 动态标识符安全边界

`Order`、`Group`、`Select`、`Omit`、`Table`、`Joins`、`Lock` 及 `WhereIn` 等方法接收的列名、表名、排序字段、联表条件仅接受受信任标识符，不接受不可信输入。值始终通过 GORM 参数化绑定，标识符不通过值占位符拼接。

`Lock(strength)` 仅接受 PostgreSQL 支持的锁强度枚举：`UPDATE`、`NO KEY UPDATE`、`SHARE`、`KEY SHARE`，非法值返回错误。如需 `OF table`、`SKIP LOCKED`、`NOWAIT`，请通过 `Clauses(clause.Locking{...})` 传入。

## 事务与迁移

### 自动事务

```go
err := client.Transaction(func(query *gpostgresql.QueryBuilder) error {
    if result := query.Create(&User{Name: "alice"}); result.Error != nil {
        return result.Error
    }
    return nil // 返回 nil 提交，返回 error 回滚
})

err = client.TransactionContext(ctx, func(query *gpostgresql.QueryBuilder) error {
    // 带 context 的自动事务
    return nil
})
```

包级：`gpostgresql.Transaction(fn)`、`gpostgresql.TransactionContext(ctx, fn)`。

### 手动事务

```go
tx, err := client.Begin(&sql.TxOptions{Isolation: sql.LevelSerializable})
if err != nil { panic(err) }
defer tx.Rollback()

tx.Query().Create(&User{Name: "alice"})
if err := tx.Commit(); err != nil { panic(err) }
```

`Begin` / `BeginContext` 接收 `*sql.TxOptions`，支持隔离级别与只读选项。`Commit` 与 `Rollback` 通过互斥锁保证一次性状态转换，并发调用安全，重复调用返回 `sql.ErrTxDone`。

### 保存点

```go
tx, _ := client.Begin()
err := tx.WithSavePoint("nested", func(query *gpostgresql.QueryBuilder) error {
    query.Create(&User{Name: "inner"})
    return errors.New("rollback to savepoint")
})
// 保存点之前的操作保留，保存点之后的操作被撤销，返回原错误。
```

`SavePoint(name)` 与 `RollbackTo(name)` 仅接受符合 PostgreSQL 标识符格式（字母或下划线开头，后跟字母、数字、下划线）的名称。

### Migrator

```go
migrator, err := client.Migrator()
err = client.AutoMigrate(&User{}, &Order{})
```

包级：`gpostgresql.Migrator()`、`gpostgresql.AutoMigrate(&User{})`。具体迁移 SQL 由 GORM PostgreSQL 方言处理。

## 插件与回调

### 插件注册

```go
err := client.Use(plugin) // plugin 实现 gorm.Plugin
```

包级：`gpostgresql.Use(plugin)`。

### 回调注册

在创建、更新、删除、查询、原生操作前后注册回调：

```go
client.RegisterBeforeCreate("my:before_create", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterCreate("my:after_create", func(db *gorm.DB) { /* ... */ })
client.RegisterBeforeUpdate("my:before_update", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterUpdate("my:after_update", func(db *gorm.DB) { /* ... */ })
client.RegisterBeforeDelete("my:before_delete", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterDelete("my:after_delete", func(db *gorm.DB) { /* ... */ })
client.RegisterBeforeQuery("my:before_query", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterQuery("my:after_query", func(db *gorm.DB) { /* ... */ })
client.RegisterBeforeRow("my:before_row", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterRow("my:after_row", func(db *gorm.DB) { /* ... */ })
client.RegisterBeforeRaw("my:before_raw", func(db *gorm.DB) { /* ... */ })
client.RegisterAfterRaw("my:after_raw", func(db *gorm.DB) { /* ... */ })
```

回调签名为 `func(*gorm.DB)`，与文档一致。包级同名函数可直接操作默认客户端。

## 模型生成器

模型生成器从现有 PostgreSQL 数据库发现元数据，生成带 GORM/JSON 标签的可编译 Go 模型。

### 编程式调用

```go
import (
    "github.com/nicexiaonie/gpostgresql/generator"
)

config := generator.DefaultConfig()
config.OutputDir = "./models"
config.Schemas = []string{"public"}
config.Tables = []string{"public.users"}
config.TablePrefix = "t_"
config.SeparateFiles = true
config.JSONTagStyle = generator.JSONTagCamelCase
config.TypeMapping = map[string]string{"citext": "string"}
config.FallbackType = "interface{}"

unknown, err := generator.GenerateFromSQLDB(ctx, sqlDB, config)
if err != nil { panic(err) }
// unknown 为无法识别的类型列表，用于日志标注，不中断生成。
```

`GenerateFromSQLDB` 接收 `*sql.DB`；`Generate` 接收自定义 `Discoverer`；`GenerateTables` 接收预发现的 `[]metadata.Table`。

### 配置

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| PackageName | `models` | 生成文件包名 |
| OutputDir | `./models` | 输出目录 |
| OutputFile | `models.go` | 单文件输出时的文件名 |
| Schemas | `[public]` | 发现的 Schema 列表 |
| Tables | - | 表筛选，支持 `schema.table` 或 `table` |
| TablePrefix | - | 表前缀，生成结构体名时去除 |
| SeparateFiles | `false` | true 按表分文件，false 单文件 |
| EnableGORMTag | `true` | 是否生成 GORM 标签 |
| EnableJSONTag | `true` | 是否生成 JSON 标签 |
| JSONTagStyle | `snake_case` | 可选 `snake_case`/`camelCase`/`original` |
| TypeMapping | - | 自定义类型映射覆盖 |
| FallbackType | `interface{}` | 未知类型回退 |

### 元数据发现

通过 `pg_catalog` 与 `information_schema` 发现表、列、主键、注释、默认值、可空、类型，支持一个或多个 Schema（默认 public），能区分不同 Schema 下的同名表。识别 identity、sequence、serial 自增机制与复合主键。

### 类型映射

内置类型映射覆盖：

| PostgreSQL 类型 | Go 类型 |
| --- | --- |
| `uuid` | `string` |
| `json` / `jsonb` | `json.RawMessage` |
| `int2` / `smallint` / `smallserial` | `int16` |
| `int4` / `integer` / `serial` | `int32` |
| `int8` / `bigint` / `bigserial` | `int64` |
| `float4` / `real` | `float32` |
| `float8` / `double precision` | `float64` |
| `numeric` / `decimal` / `money` | `string` |
| `text` / `varchar` / `char` / `bpchar` / `citext` / `name` | `string` |
| `bytea` | `[]byte` |
| `timestamp` / `timestamptz` / `date` | `time.Time` |
| `interval` | `time.Duration` |
| `inet` / `cidr` | `net.IP` / `net.IPNet` |
| 数组（如 `_int4`） | `[]<元素类型>` |
| `enum` | `string` |

自定义类型映射通过 `TypeMapping` 覆盖，键可为 `schema.type`、`type` 或格式化类型名。无法识别的类型回退到 `FallbackType`（默认 `interface{}`）并在返回的未知类型列表中标注，不中断生成。

### 稳定与原子输出

表与列按稳定顺序排序，相同输入重复生成结果一致。输出采用临时文件写入后原子重命名，生成失败时不替换已有文件。生成的 Go 代码通过 `go/format` 格式化，格式化失败不写入。

## 命令行工具

### 安装

```bash
go install github.com/nicexiaonie/gpostgresql/cmd/gpostgresql-gen@latest
```

### 初始化默认配置

```bash
gpostgresql-gen init
```

在当前目录生成 `gpostgresql.yaml`，不覆盖已有文件。

### 生成模型

```bash
gpostgresql-gen generate \
    --host localhost \
    --port 5432 \
    --user postgres \
    --password secret \
    --database app \
    --output ./models \
    --package models \
    --schemas public \
    --tables public.users,public.orders \
    --output-mode split \
    --json-tag-style camelCase
```

### 参数

| 参数 | 说明 |
| --- | --- |
| `--config` | YAML 或 JSON 配置文件路径 |
| `--host` | 主机 |
| `--port` | 端口 |
| `--user` | 用户名 |
| `--password` | 密码 |
| `--database` | 数据库名 |
| `--ssl-mode` | SSL 模式 |
| `--schemas` | Schema 列表，逗号分隔 |
| `--output` | 输出目录 |
| `--package` | 包名 |
| `--tables` | 表筛选，逗号分隔 |
| `--table-prefix` | 表前缀 |
| `--output-mode` | `single` 或 `split` |
| `--json-tag-style` | `snake_case` / `camelCase` / `original` |
| `--gorm-tags` | `true` / `false` |
| `--json-tags` | `true` / `false` |
| `--type-map` | 类型映射，格式 `PostgreSQL类型=Go类型`，可重复 |

命令行参数覆盖配置文件中的同名项。

### 配置文件

默认查找顺序：当前目录下的 `gpostgresql.yaml`、`gpostgresql.yml`、`gpostgresql.json`。YAML 示例：

```yaml
host: localhost
port: 5432
user: postgres
password: ""
database: postgres
ssl_mode: prefer
schemas: [public]
output: models
package: models
tables: []
table_prefix: ""
output_mode: split
json_tag_style: snake_case
gorm_tags: true
json_tags: true
type_mappings:
  citext: string
```

### 错误与退出码

连接失败、元数据查询失败或写入失败时，程序以非零退出码退出并向标准错误输出明确信息。退出码：`0` 成功，`1` 运行失败，`2` 参数错误。

## 测试

### 单元测试

单元测试不依赖数据库，使用 sqlmock 与 GORM DryRun 模式：

```bash
go test ./...
go test -race ./...
```

### 集成测试

集成测试依赖真实 PostgreSQL，通过环境变量控制启用与连接：

```bash
GPOSTGRESQL_INTEGRATION=1 \
PGHOST=127.0.0.1 \
PGPORT=5432 \
PGUSER=postgres \
PGPASSWORD=secret \
PGDATABASE=postgres \
PGSSLMODE=disable \
go test -run TestPostgreSQLIntegration -v ./...
```

集成测试覆盖：连接池参数生效、健康检查正常与超时、慢查询被记录、CRUD 与批量创建、上下文超时取消、作用域复用、自动事务提交与回滚、手动事务、Serializable 隔离级别、只读事务写拒绝、保存点回滚、AutoMigrate、插件注册与回调触发（创建/更新/删除前后六组）、元数据发现与模型生成端到端、生成模型可被独立编译。

未设置 `GPOSTGRESQL_INTEGRATION=1` 时集成测试自动跳过。

## 模块结构

```
gpostgresql/
├── client.go              # 客户端与默认客户端
├── config.go              # 配置与 DSN
├── query.go               # QueryBuilder 与 CRUD 透传
├── transaction.go         # 事务、保存点与迁移
├── hooks.go               # 插件与回调
├── integration_test.go    # PostgreSQL 集成测试
├── cli/                   # 命令行配置与入口
├── cmd/gpostgresql-gen/   # 命令行程序
├── generator/             # 模型生成器
└── internal/metadata/     # PostgreSQL 元数据发现
```
