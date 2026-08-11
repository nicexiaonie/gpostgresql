package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	ExitOK      = 0
	ExitUsage   = 2
	ExitFailure = 1
)

// Runner 连接实际模型生成器。配置合并和命令解析不依赖生成器接口。
type Runner interface {
	Run(context.Context, Config) error
}

type RunnerFunc func(context.Context, Config) error

func (function RunnerFunc) Run(ctx context.Context, config Config) error {
	return function(ctx, config)
}

type App struct {
	Runner Runner
	Stdout io.Writer
	Stderr io.Writer
	Getwd  func() (string, error)
}

func (app App) Run(ctx context.Context, args []string) int {
	stdout := app.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := app.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	getwd := app.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}
	if len(args) > 0 && args[0] == "init" {
		return app.runInit(args[1:], stdout, stderr, getwd)
	}
	if len(args) > 0 && args[0] == "generate" {
		args = args[1:]
	}
	return app.runGenerate(ctx, args, stderr, getwd)
}

func (app App) runInit(args []string, stdout, stderr io.Writer, getwd func() (string, error)) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "", "配置文件路径")
	if err := flags.Parse(args); err != nil {
		return ExitUsage
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "init 不接受位置参数")
		return ExitUsage
	}
	if *path == "" {
		cwd, err := getwd()
		if err != nil {
			fmt.Fprintf(stderr, "获取当前目录: %v\n", err)
			return ExitFailure
		}
		*path = filepath.Join(cwd, defaultConfigNames[0])
	}
	if err := WriteDefaultConfig(*path); err != nil {
		fmt.Fprintln(stderr, err)
		return ExitFailure
	}
	fmt.Fprintf(stdout, "已创建配置文件 %s\n", *path)
	return ExitOK
}

func (app App) runGenerate(ctx context.Context, args []string, stderr io.Writer, getwd func() (string, error)) int {
	parsed, err := parseGenerateFlags(args, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stderr, err)
		}
		return ExitUsage
	}

	config := DefaultConfig()
	configPath := parsed.configPath
	if configPath == "" {
		cwd, err := getwd()
		if err != nil {
			fmt.Fprintf(stderr, "获取当前目录: %v\n", err)
			return ExitFailure
		}
		if found, ok, err := FindDefaultConfig(cwd); err != nil {
			fmt.Fprintln(stderr, err)
			return ExitFailure
		} else if ok {
			configPath = found
		}
	}
	if configPath != "" {
		config, err = LoadConfig(configPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return ExitFailure
		}
	}
	if err := parsed.apply(&config); err != nil {
		fmt.Fprintln(stderr, err)
		return ExitUsage
	}
	if err := validateConfig(config); err != nil {
		fmt.Fprintln(stderr, err)
		return ExitUsage
	}
	if app.Runner == nil {
		fmt.Fprintln(stderr, "模型生成器运行入口尚未接入")
		return ExitFailure
	}
	if err := app.Runner.Run(ctx, config); err != nil {
		fmt.Fprintf(stderr, "生成模型失败: %v\n", err)
		return ExitFailure
	}
	return ExitOK
}

type generateFlags struct {
	configPath string
	values     map[string]string
	set        map[string]bool
	types      stringListFlag
}

func parseGenerateFlags(args []string, stderr io.Writer) (generateFlags, error) {
	result := generateFlags{values: make(map[string]string), set: make(map[string]bool)}
	set := flag.NewFlagSet("generate", flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&result.configPath, "config", "", "YAML 或 JSON 配置文件")
	for _, name := range []string{"host", "port", "user", "password", "database", "ssl-mode", "schemas", "output", "package", "tables", "table-prefix", "output-mode", "json-tag-style", "gorm-tags", "json-tags"} {
		set.Var(stringValue{target: result.values, name: name}, name, name)
	}
	set.Var(&result.types, "type-map", "PostgreSQL类型=Go类型，可重复")
	if err := set.Parse(args); err != nil {
		return result, err
	}
	if set.NArg() != 0 {
		return result, fmt.Errorf("不支持的位置参数: %s", strings.Join(set.Args(), " "))
	}
	set.Visit(func(item *flag.Flag) { result.set[item.Name] = true })
	return result, nil
}

type stringValue struct {
	target map[string]string
	name   string
}

func (value stringValue) String() string { return value.target[value.name] }
func (value stringValue) Set(input string) error {
	value.target[value.name] = input
	return nil
}

type stringListFlag []string

func (values *stringListFlag) String() string { return strings.Join(*values, ",") }
func (values *stringListFlag) Set(value string) error {
	*values = append(*values, value)
	return nil
}

func (flags generateFlags) apply(config *Config) error {
	stringFields := map[string]*string{
		"host": &config.Host, "user": &config.User, "password": &config.Password,
		"database": &config.Database, "ssl-mode": &config.SSLMode, "output": &config.Output,
		"package": &config.Package, "table-prefix": &config.TablePrefix,
		"output-mode": &config.OutputMode, "json-tag-style": &config.JSONTagStyle,
	}
	for name, target := range stringFields {
		if flags.set[name] {
			*target = flags.values[name]
		}
	}
	if flags.set["port"] {
		port, err := strconv.Atoi(flags.values["port"])
		if err != nil {
			return fmt.Errorf("无效端口 %q", flags.values["port"])
		}
		config.Port = port
	}
	for name, target := range map[string]*[]string{"schemas": &config.Schemas, "tables": &config.Tables} {
		if flags.set[name] {
			*target = splitCSV(flags.values[name])
		}
	}
	for name, target := range map[string]*bool{"gorm-tags": &config.GORMTags, "json-tags": &config.JSONTags} {
		if flags.set[name] {
			parsed, err := strconv.ParseBool(flags.values[name])
			if err != nil {
				return fmt.Errorf("%s 必须是 true 或 false", name)
			}
			*target = parsed
		}
	}
	if len(flags.types) > 0 {
		if config.TypeMappings == nil {
			config.TypeMappings = make(map[string]string)
		}
		for _, mapping := range flags.types {
			postgresType, goType, ok := strings.Cut(mapping, "=")
			if !ok || strings.TrimSpace(postgresType) == "" || strings.TrimSpace(goType) == "" {
				return fmt.Errorf("type-map 必须使用 PostgreSQL类型=Go类型 格式: %q", mapping)
			}
			config.TypeMappings[strings.TrimSpace(postgresType)] = strings.TrimSpace(goType)
		}
	}
	return nil
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func validateConfig(config Config) error {
	if strings.TrimSpace(config.Host) == "" {
		return errors.New("host 不能为空")
	}
	if config.Port < 1 || config.Port > 65535 {
		return fmt.Errorf("port 必须在 1-65535 之间: %d", config.Port)
	}
	if strings.TrimSpace(config.User) == "" {
		return errors.New("user 不能为空")
	}
	if strings.TrimSpace(config.Database) == "" {
		return errors.New("database 不能为空")
	}
	if strings.TrimSpace(config.Output) == "" || strings.TrimSpace(config.Package) == "" {
		return errors.New("output 和 package 不能为空")
	}
	switch strings.ToLower(config.OutputMode) {
	case "split", "separate", "single":
	default:
		return fmt.Errorf("output-mode 必须是 split 或 single: %q", config.OutputMode)
	}
	switch config.JSONTagStyle {
	case "snake_case", "camelCase", "original":
	default:
		return fmt.Errorf("json-tag-style 必须是 snake_case、camelCase 或 original: %q", config.JSONTagStyle)
	}
	return nil
}
