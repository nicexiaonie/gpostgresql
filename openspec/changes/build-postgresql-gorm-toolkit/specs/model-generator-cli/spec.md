## Purpose

提供通过命令行参数及 YAML/JSON 配置文件运行 PostgreSQL 模型生成器的能力，复用模型生成器的全部配置。

## ADDED Requirements

### Requirement: 命令行参数

系统 SHALL 提供命令行程序，支持通过参数指定连接信息、输出目录、包名、表筛选、前缀、输出方式、JSON 标签风格和类型映射。命令行参数 SHALL 能覆盖配置文件中的同名项。

#### Scenario: 纯命令行运行

- **WHEN** 仅通过命令行参数指定连接和输出
- **THEN** 生成器按参数运行并输出模型

#### Scenario: 参数覆盖配置文件

- **WHEN** 同时提供配置文件和命令行参数
- **THEN** 命令行参数覆盖配置文件中的同名项

### Requirement: 配置文件支持

系统 SHALL 支持 YAML 和 JSON 配置文件，并按约定顺序查找默认配置文件。系统 SHALL 提供初始化命令生成默认配置文件。

#### Scenario: 使用 YAML 配置

- **WHEN** 提供 YAML 配置文件运行
- **THEN** 生成器按配置内容运行

#### Scenario: 初始化默认配置

- **WHEN** 调用初始化命令
- **THEN** 在当前目录生成默认配置文件且内容可用

### Requirement: 错误与退出码

系统 SHALL 在连接失败、元数据查询失败或写入失败时返回非零退出码并向标准错误输出明确信息。

#### Scenario: 连接失败

- **WHEN** 数据库不可达时运行
- **THEN** 程序以非零退出码退出并输出连接错误信息
