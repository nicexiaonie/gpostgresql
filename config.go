package gpostgresql

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm/logger"
)

const (
	defaultPort               = 5432
	defaultSSLMode            = "prefer"
	defaultTimezone           = "UTC"
	defaultConnectTimeout     = 5 * time.Second
	defaultHealthCheckTimeout = 5 * time.Second
	defaultMaxIdleConns       = 10
	defaultMaxOpenConns       = 100
	defaultConnMaxLifetime    = time.Hour
	defaultConnMaxIdleTime    = 10 * time.Minute
	defaultSlowThreshold      = 200 * time.Millisecond
)

var validSSLModes = map[string]struct{}{
	"disable": {}, "allow": {}, "prefer": {}, "require": {}, "verify-ca": {}, "verify-full": {},
}

// Config 定义 PostgreSQL 客户端配置。
type Config struct {
	Host               string
	Port               int
	User               string
	Password           string
	Database           string
	SSLMode            string
	Timezone           string
	SearchPath         []string
	ApplicationName    string
	ConnectTimeout     time.Duration
	HealthCheckTimeout time.Duration
	MaxIdleConns       int
	MaxOpenConns       int
	ConnMaxLifetime    time.Duration
	ConnMaxIdleTime    time.Duration
	SlowThreshold      time.Duration
	LogLevel           logger.LogLevel
	Logger             logger.Interface
}

// DefaultConfig 返回带默认值的配置。
func DefaultConfig() *Config {
	return &Config{
		Host:               "localhost",
		Port:               defaultPort,
		SSLMode:            defaultSSLMode,
		Timezone:           defaultTimezone,
		ConnectTimeout:     defaultConnectTimeout,
		HealthCheckTimeout: defaultHealthCheckTimeout,
		MaxIdleConns:       defaultMaxIdleConns,
		MaxOpenConns:       defaultMaxOpenConns,
		ConnMaxLifetime:    defaultConnMaxLifetime,
		ConnMaxIdleTime:    defaultConnMaxIdleTime,
		SlowThreshold:      defaultSlowThreshold,
		LogLevel:           logger.Warn,
	}
}

// Validate 校验配置。
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("postgresql config is nil")
	}
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("postgresql host is required")
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("postgresql port must be between 1 and 65535: %d", c.Port)
	}
	if strings.TrimSpace(c.User) == "" {
		return errors.New("postgresql user is required")
	}
	if strings.TrimSpace(c.Database) == "" {
		return errors.New("postgresql database is required")
	}
	if _, ok := validSSLModes[c.SSLMode]; !ok {
		return fmt.Errorf("invalid PostgreSQL sslmode: %q", c.SSLMode)
	}
	if c.ConnectTimeout < 0 || c.HealthCheckTimeout <= 0 {
		return errors.New("postgresql timeouts must be positive")
	}
	if c.MaxIdleConns < 0 || c.MaxOpenConns < 0 {
		return errors.New("postgresql connection pool sizes cannot be negative")
	}
	if c.MaxOpenConns > 0 && c.MaxIdleConns > c.MaxOpenConns {
		return errors.New("postgresql max idle connections cannot exceed max open connections")
	}
	return nil
}

// DSN 返回 PostgreSQL key-value 连接串。
func (c *Config) DSN() (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	values := [][2]string{
		{"host", c.Host},
		{"port", strconv.Itoa(c.Port)},
		{"user", c.User},
		{"password", c.Password},
		{"dbname", c.Database},
		{"sslmode", c.SSLMode},
	}
	if c.Timezone != "" {
		values = append(values, [2]string{"TimeZone", c.Timezone})
	}
	if len(c.SearchPath) > 0 {
		values = append(values, [2]string{"search_path", strings.Join(c.SearchPath, ",")})
	}
	if c.ApplicationName != "" {
		values = append(values, [2]string{"application_name", c.ApplicationName})
	}
	if c.ConnectTimeout > 0 {
		seconds := int(c.ConnectTimeout / time.Second)
		if seconds == 0 {
			seconds = 1
		}
		values = append(values, [2]string{"connect_timeout", strconv.Itoa(seconds)})
	}

	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, value[0]+"="+quoteDSNValue(value[1]))
	}
	return strings.Join(parts, " "), nil
}

// quoteDSNValue 按 pgx/libpq 的 key-value DSN 规则对值进行引用与转义。
// 当值包含任意 ASCII 空白（空格、\t、\n、\r、\v、\f）、反斜杠或单引号时，
// 用单引号包裹并对反斜杠和单引号转义，避免值被当作 DSN 分隔符截断。
func quoteDSNValue(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\n\r\v\f\\'") {
		return value
	}
	replacer := strings.NewReplacer(`\`, `\\`, `'`, `\'`)
	return "'" + replacer.Replace(value) + "'"
}

// Clone 返回配置的深拷贝。
func (c *Config) Clone() *Config {
	if c == nil {
		return nil
	}
	clone := *c
	clone.SearchPath = append([]string(nil), c.SearchPath...)
	return &clone
}

func (c *Config) WithHost(host string) *Config         { c.Host = host; return c }
func (c *Config) WithPort(port int) *Config            { c.Port = port; return c }
func (c *Config) WithUser(user string) *Config         { c.User = user; return c }
func (c *Config) WithPassword(password string) *Config { c.Password = password; return c }
func (c *Config) WithDatabase(database string) *Config { c.Database = database; return c }
func (c *Config) WithSSLMode(mode string) *Config      { c.SSLMode = mode; return c }
func (c *Config) WithTimezone(timezone string) *Config { c.Timezone = timezone; return c }
func (c *Config) WithSearchPath(schemas ...string) *Config {
	c.SearchPath = append([]string(nil), schemas...)
	return c
}
func (c *Config) WithApplicationName(name string) *Config { c.ApplicationName = name; return c }
func (c *Config) WithConnectTimeout(timeout time.Duration) *Config {
	c.ConnectTimeout = timeout
	return c
}
func (c *Config) WithHealthCheckTimeout(timeout time.Duration) *Config {
	c.HealthCheckTimeout = timeout
	return c
}
func (c *Config) WithPool(maxIdle, maxOpen int) *Config {
	c.MaxIdleConns, c.MaxOpenConns = maxIdle, maxOpen
	return c
}
func (c *Config) WithConnMaxLifetime(lifetime time.Duration) *Config {
	c.ConnMaxLifetime = lifetime
	return c
}
func (c *Config) WithConnMaxIdleTime(idle time.Duration) *Config { c.ConnMaxIdleTime = idle; return c }
func (c *Config) WithSlowThreshold(threshold time.Duration) *Config {
	c.SlowThreshold = threshold
	return c
}
func (c *Config) WithLogLevel(level logger.LogLevel) *Config { c.LogLevel = level; return c }
func (c *Config) WithLogger(log logger.Interface) *Config    { c.Logger = log; return c }
