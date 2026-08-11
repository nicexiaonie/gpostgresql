## Purpose

提供 PostgreSQL Schema 元数据发现、类型映射、模型渲染及稳定、原子的文件输出能力，从现有数据库生成带 GORM/JSON 标签的 Go 模型。

## ADDED Requirements

### Requirement: Schema 元数据发现

系统 SHALL 通过 PostgreSQL 系统目录或 information_schema 发现指定 Schema 下的表、列、主键、注释、默认值、是否可空及类型信息。系统 SHALL 支持发现一个或多个 Schema，默认处理 public。系统 SHALL 能区分不同 Schema 下的同名表。

#### Scenario: 发现 public 表

- **WHEN** 不指定 Schema 时执行发现
- **THEN** 返回 public Schema 下的表及其列信息

#### Scenario: 指定多 Schema

- **WHEN** 指定多个 Schema 执行发现
- **THEN** 返回各 Schema 下的表且能区分所属 Schema

### Requirement: PostgreSQL 类型映射

系统 SHALL 将 PostgreSQL 类型映射为 Go 类型，至少覆盖 UUID、JSON、JSONB、数组、numeric、timestamp、timestamptz、enum 和用户自定义类型。系统 SHALL 支持通过配置覆盖默认类型映射。无法确定的用户自定义类型 SHALL 允许通过类型映射配置解决，不得擅自退化为错误类型。

#### Scenario: 映射 JSONB

- **WHEN** 列类型为 jsonb
- **THEN** 生成的 Go 字段类型为可表达 JSON 的类型且标签标注 jsonb

#### Scenario: 映射 timestamptz

- **WHEN** 列类型为 timestamp with time zone
- **THEN** 生成的 Go 字段类型为带时区的时间类型

#### Scenario: 自定义类型映射

- **WHEN** 配置为某自定义类型指定 Go 类型
- **THEN** 生成结果使用该指定类型

### Requirement: 主键与自增识别

系统 SHALL 识别主键及 PostgreSQL 的 identity、sequence 和 serial 自增机制，并在生成的标签中正确标注。系统 SHALL 支持复合主键。

#### Scenario: 识别 identity 主键

- **WHEN** 列为 identity 主键
- **THEN** 生成结果标注主键且自增标注与 identity 语义一致

#### Scenario: 复合主键

- **WHEN** 表具有由多列组成的复合主键
- **THEN** 生成结果将所有主键列标注为主键

### Requirement: 模型渲染与标签

系统 SHALL 生成可编译的 Go 模型代码，包含 GORM 和 JSON 标签。系统 SHALL 支持 JSON 标签风格选择，至少包括 snake_case、camelCase 和原始名。系统 SHALL 支持开关 GORM 标签和 JSON 标签。

#### Scenario: 生成可编译模型

- **WHEN** 对一张表生成模型
- **THEN** 生成的代码可被 Go 编译且字段与列对应

#### Scenario: 选择 JSON 标签风格

- **WHEN** 配置 JSON 标签风格为 camelCase
- **THEN** 生成的 JSON 标签使用 camelCase 命名

### Requirement: 表筛选与输出方式

系统 SHALL 支持按表名筛选生成范围，支持表前缀处理。系统 SHALL 支持单文件输出和按表分文件输出。

#### Scenario: 指定表生成

- **WHEN** 配置仅生成指定表
- **THEN** 只生成这些表的模型

#### Scenario: 分文件输出

- **WHEN** 配置按表分文件输出
- **THEN** 每张表生成独立文件且包名一致

### Requirement: 稳定与原子输出

系统 SHALL 对表和列按稳定顺序排序，保证相同输入重复生成结果一致。系统 SHALL 采用原子写入，生成失败时不得破坏已有输出文件。

#### Scenario: 重复生成一致

- **WHEN** 对同一数据库连续生成两次
- **THEN** 两次输出内容完全一致

#### Scenario: 生成失败不破坏

- **WHEN** 生成过程中发生错误
- **THEN** 已有输出文件保持原样，不被部分写入破坏
