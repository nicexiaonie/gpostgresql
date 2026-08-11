package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var defaultConfigNames = []string{
	"gpostgresql.yaml",
	"gpostgresql.yml",
	"gpostgresql.json",
}

// Config 是模型生成命令的完整配置。
type Config struct {
	Host         string            `json:"host"`
	Port         int               `json:"port"`
	User         string            `json:"user"`
	Password     string            `json:"password"`
	Database     string            `json:"database"`
	SSLMode      string            `json:"ssl_mode"`
	Schemas      []string          `json:"schemas"`
	Output       string            `json:"output"`
	Package      string            `json:"package"`
	Tables       []string          `json:"tables"`
	TablePrefix  string            `json:"table_prefix"`
	OutputMode   string            `json:"output_mode"`
	JSONTagStyle string            `json:"json_tag_style"`
	GORMTags     bool              `json:"gorm_tags"`
	JSONTags     bool              `json:"json_tags"`
	TypeMappings map[string]string `json:"type_mappings"`
}

// DefaultConfig 返回可直接编辑的默认配置。
func DefaultConfig() Config {
	return Config{
		Host:         "localhost",
		Port:         5432,
		User:         "postgres",
		Database:     "postgres",
		SSLMode:      "prefer",
		Schemas:      []string{"public"},
		Output:       "models",
		Package:      "models",
		OutputMode:   "split",
		JSONTagStyle: "snake_case",
		GORMTags:     true,
		JSONTags:     true,
		TypeMappings: map[string]string{},
	}
}

// FindDefaultConfig 按约定顺序查找当前目录的配置文件。
func FindDefaultConfig(dir string) (string, bool, error) {
	for _, name := range defaultConfigNames {
		path := filepath.Join(dir, name)
		_, err := os.Stat(path)
		switch {
		case err == nil:
			return path, true, nil
		case errors.Is(err, os.ErrNotExist):
			continue
		default:
			return "", false, fmt.Errorf("检查配置文件 %s: %w", path, err)
		}
	}
	return "", false, nil
}

// LoadConfig 从 YAML 或 JSON 文件读取配置，并以默认值补齐未设置项。
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("读取配置文件 %s: %w", path, err)
	}
	config := DefaultConfig()
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		if err := json.Unmarshal(data, &config); err != nil {
			return Config{}, fmt.Errorf("解析 JSON 配置 %s: %w", path, err)
		}
	case ".yaml", ".yml":
		values, err := parseYAML(data)
		if err != nil {
			return Config{}, fmt.Errorf("解析 YAML 配置 %s: %w", path, err)
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			return Config{}, fmt.Errorf("转换 YAML 配置 %s: %w", path, err)
		}
		if err := json.Unmarshal(encoded, &config); err != nil {
			return Config{}, fmt.Errorf("应用 YAML 配置 %s: %w", path, err)
		}
	default:
		return Config{}, fmt.Errorf("不支持的配置格式 %q，仅支持 .yaml、.yml 和 .json", filepath.Ext(path))
	}
	if config.TypeMappings == nil {
		config.TypeMappings = map[string]string{}
	}
	return config, nil
}

// WriteDefaultConfig 在目标路径创建默认 YAML 配置，不覆盖已有文件。
func WriteDefaultConfig(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("配置文件已存在: %s", path)
		}
		return fmt.Errorf("创建配置文件 %s: %w", path, err)
	}
	content := []byte("host: localhost\nport: 5432\nuser: postgres\npassword: \"\"\ndatabase: postgres\nssl_mode: prefer\nschemas: [public]\noutput: models\npackage: models\ntables: []\ntable_prefix: \"\"\noutput_mode: split\njson_tag_style: snake_case\ngorm_tags: true\njson_tags: true\ntype_mappings: {}\n")
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return fmt.Errorf("写入配置文件 %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("关闭配置文件 %s: %w", path, err)
	}
	return nil
}

func parseYAML(data []byte) (map[string]any, error) {
	result := make(map[string]any)
	var section string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for lineNumber := 1; scanner.Scan(); lineNumber++ {
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("第 %d 行缺少 key: value", lineNumber)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if indent > 0 {
			if section == "" {
				return nil, fmt.Errorf("第 %d 行存在无父级的缩进", lineNumber)
			}
			mapping, ok := result[section].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("第 %d 行的父级 %s 不是映射", lineNumber, section)
			}
			mapping[key] = yamlScalar(value)
			continue
		}
		section = ""
		if value == "" {
			section = key
			result[key] = map[string]any{}
			continue
		}
		result[key] = yamlScalar(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func yamlScalar(value string) any {
	value = strings.TrimSpace(strings.SplitN(value, " #", 2)[0])
	if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
		if value[0] == '"' {
			if unquoted, err := strconv.Unquote(value); err == nil {
				return unquoted
			}
		}
		return value[1 : len(value)-1]
	}
	if value == "{}" {
		return map[string]any{}
	}
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		inside := strings.TrimSpace(value[1 : len(value)-1])
		if inside == "" {
			return []string{}
		}
		parts := strings.Split(inside, ",")
		items := make([]string, 0, len(parts))
		for _, part := range parts {
			items = append(items, fmt.Sprint(yamlScalar(strings.TrimSpace(part))))
		}
		return items
	}
	if parsed, err := strconv.ParseBool(value); err == nil {
		return parsed
	}
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	if value == "null" || value == "~" {
		return nil
	}
	return value
}
