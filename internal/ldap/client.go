// Package ldap 封装 OpenLDAP 连接与 HR → LDAP 的人员同步。
// 只写属性，不碰 userPassword；写账号用 hr-writer，绝不用 cn=admin。
package ldap

import (
	"fmt"
	"net"
	"strings"
	"time"

	ldapv3 "github.com/go-ldap/ldap/v3"

	"hrms/internal/config"
)

// Client 一次同步任务使用的 LDAP 连接。
type Client struct {
	conn      *ldapv3.Conn
	baseDN    string
	peopleDN  string
	disabledDN string
}

// Dial 建立连接并用配置的 hr-writer 账号 bind。
func Dial(cfg config.LDAPConfig) (*Client, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("LDAP 同步未启用（ldap.enabled=false）")
	}
	if cfg.Host == "" || cfg.BindDN == "" {
		return nil, fmt.Errorf("ldap.host / ldap.bind_dn 未配置")
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	timeout := time.Duration(cfg.TimeoutSecond) * time.Second
	raw, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("连接 LDAP %s 失败: %w", addr, err)
	}
	conn := ldapv3.NewConn(raw, false)
	conn.SetTimeout(timeout)
	if err := conn.Bind(cfg.BindDN, cfg.BindPassword); err != nil {
		conn.Close()
		return nil, fmt.Errorf("LDAP bind 失败（检查 hr-writer 账号口令）: %w", err)
	}
	return &Client{
		conn:       conn,
		baseDN:     strings.TrimSpace(cfg.BaseDN),
		peopleDN:   fmt.Sprintf("%s,%s", cfg.PeopleOU, cfg.BaseDN),
		disabledDN: fmt.Sprintf("%s,%s", cfg.DisabledOU, cfg.BaseDN),
	}, nil
}

// Test 验证连接与 bind，返回可读的诊断信息。
func Test(cfg config.LDAPConfig) (string, error) {
	c, err := Dial(cfg)
	if err != nil {
		return "", err
	}
	defer c.Close()
	// 用一次子树搜索确认 hr-writer 至少有读权限。
	req := ldapv3.NewSearchRequest(c.baseDN, ldapv3.ScopeBaseObject, ldapv3.NeverDerefAliases,
		0, 5, false, "(objectClass=*)", []string{"namingContexts"}, nil)
	if _, err := c.conn.Search(req); err != nil {
		return "", fmt.Errorf("LDAP 搜索根条目失败（检查读权限）: %w", err)
	}
	return fmt.Sprintf("连接与 bind 成功：%s:%d，base=%s，bind_dn=%s",
		cfg.Host, cfg.Port, cfg.BaseDN, cfg.BindDN), nil
}

// Close 释放连接。
func (c *Client) Close() { c.conn.Close() }

// findDN 按工号（uid）在整棵后缀树下查找当前 DN。
// 找不到返回 ("", nil)，让调用方决定新增。
func (c *Client) findDN(employeeNo string) (string, error) {
	filter := fmt.Sprintf("(uid=%s)", ldapv3.EscapeFilter(employeeNo))
	req := ldapv3.NewSearchRequest(c.baseDN, ldapv3.ScopeWholeSubtree, ldapv3.NeverDerefAliases,
		1, 5, false, filter, []string{"uid"}, nil)
	res, err := c.conn.Search(req)
	if err != nil {
		return "", err
	}
	if len(res.Entries) == 0 {
		return "", nil
	}
	return res.Entries[0].DN, nil
}
