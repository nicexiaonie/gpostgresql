package cli

import (
	"context"
	"fmt"
	"strings"

	gpostgresql "github.com/nicexiaonie/gpostgresql"
	"github.com/nicexiaonie/gpostgresql/generator"
	"github.com/nicexiaonie/gpostgresql/internal/metadata"
)

// GeneratorRunner 将 CLI 配置转换为生成器配置并执行完整生成流程。
type GeneratorRunner struct{}

func (GeneratorRunner) Run(ctx context.Context, config Config) error {
	clientConfig := gpostgresql.DefaultConfig().
		WithHost(config.Host).
		WithPort(config.Port).
		WithUser(config.User).
		WithPassword(config.Password).
		WithDatabase(config.Database).
		WithSSLMode(config.SSLMode).
		WithSearchPath(config.Schemas...)
	client, err := gpostgresql.NewClient(clientConfig)
	if err != nil {
		return fmt.Errorf("连接 PostgreSQL: %w", err)
	}
	defer client.Close()
	sqlDB, err := client.SqlDB()
	if err != nil {
		return fmt.Errorf("获取 PostgreSQL 连接: %w", err)
	}

	generatorConfig := generator.DefaultConfig()
	generatorConfig.PackageName = config.Package
	generatorConfig.OutputDir = config.Output
	generatorConfig.Schemas = append([]string(nil), config.Schemas...)
	generatorConfig.Tables = append([]string(nil), config.Tables...)
	generatorConfig.TablePrefix = config.TablePrefix
	generatorConfig.EnableGORMTag = config.GORMTags
	generatorConfig.EnableJSONTag = config.JSONTags
	generatorConfig.JSONTagStyle = generator.JSONTagStyle(config.JSONTagStyle)
	generatorConfig.TypeMapping = copyMappings(config.TypeMappings)
	switch strings.ToLower(config.OutputMode) {
	case "split", "separate":
		generatorConfig.SeparateFiles = true
	case "single":
		generatorConfig.SeparateFiles = false
	default:
		return fmt.Errorf("output-mode 必须是 split 或 single: %q", config.OutputMode)
	}
	if _, err := generator.Generate(ctx, metadata.NewDiscoverer(sqlDB), generatorConfig); err != nil {
		return err
	}
	return nil
}

func copyMappings(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
