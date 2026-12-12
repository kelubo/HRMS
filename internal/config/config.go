// Package config 定义 HRMS 各组件共享的配置结构。
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config 全局配置，对应 configs/config.yaml（该文件不入库）。
type Config struct {
	Server ServerConfig `yaml:"server"`
	MySQL  MySQLConfig  `yaml:"mysql"`
	Auth   AuthConfig   `yaml:"auth"`
	LDAP   LDAPConfig   `yaml:"ldap"`
}

// ServerConfig HTTP API 参数。前端由 Nginx 托管，/hrms/api 反向代理到该服务。
type ServerConfig struct {
	Listen string `yaml:"listen"`
}

// MySQLConfig 数据库连接参数。
type MySQLConfig struct {
	DSN             string `yaml:"dsn"`
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime int    `yaml:"conn_max_lifetime_minutes"`
}

// AuthConfig 本地登录配置。当前 provider 仅 local，LDAP 仅用于人员同步，不用于登录。
type AuthConfig struct {
	Provider        string     `yaml:"provider"`
	SessionTTLHours int        `yaml:"session_ttl_hours"`
	Users           []AuthUser `yaml:"users"`
}

// AuthUser 本地账号。密码只保存 PBKDF2 哈希，不保存明文。
type AuthUser struct {
	Username     string `yaml:"username" json:"username"`
	PasswordHash string `yaml:"password_hash" json:"-"`
}

// LDAPConfig 人员同步用的 LDAP 连接参数。
// bind_dn 必须是 hr-writer（仅 People/Disabled 写权限），不能用 cn=admin。
type LDAPConfig struct {
	Enabled       bool   `yaml:"enabled"`
	Host          string `yaml:"host"`
	Port          int    `yaml:"port"`
	BaseDN        string `yaml:"base_dn"`
	BindDN        string `yaml:"bind_dn"`
	BindPassword  string `yaml:"bind_password"`
	PeopleOU      string `yaml:"people_ou"`
	DisabledOU    string `yaml:"disabled_ou"`
	TimeoutSecond int    `yaml:"timeout_seconds"`
}

// Load 从指定路径加载 YAML 配置。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置 %s 失败: %w", path, err)
	}
	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("解析配置 %s 失败: %w", path, err)
	}
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = "127.0.0.1:8087"
	}
	if cfg.Auth.Provider == "" {
		cfg.Auth.Provider = "local"
	}
	if cfg.LDAP.Port <= 0 {
		cfg.LDAP.Port = 389
	}
	if cfg.LDAP.PeopleOU == "" {
		cfg.LDAP.PeopleOU = "ou=People"
	}
	if cfg.LDAP.DisabledOU == "" {
		cfg.LDAP.DisabledOU = "ou=Disabled"
	}
	if cfg.LDAP.TimeoutSecond <= 0 {
		cfg.LDAP.TimeoutSecond = 5
	}
	return cfg, nil
}
