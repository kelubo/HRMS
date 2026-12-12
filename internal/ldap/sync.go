package ldap

import (
	"fmt"
	"strings"

	ldapv3 "github.com/go-ldap/ldap/v3"

	"hrms/internal/store"
)

// 属性名常量，集中在此便于日后对照 IAM schema 审计。
const (
	attrNSAccountLock = "nsAccountLock"
	attrObjectClass   = "objectClass"
)

// entryDN 生成固定形状的 DN：公司/部门只进属性，永不进 DN。
func (c *Client) entryDN(employeeNo string, active bool) string {
	ou := c.peopleDN
	if !active {
		ou = c.disabledDN
	}
	return fmt.Sprintf("uid=%s,%s", ldapv3.EscapeDN(employeeNo), ou)
}

// profileAttributes 返回员工身份属性（不含密码、不含 objectClass）。
// 值为空的字段用 DeleteAttribute 清掉旧值，避免离职调岗后残留。
func profileAttributes(e *store.Employee) []ldapv3.Change {
	replace := func(attr, value string) *ldapv3.Change {
		if strings.TrimSpace(value) == "" {
			return &ldapv3.Change{
				Operation: ldapv3.DeleteAttribute,
				Modification: ldapv3.PartialAttribute{Type: attr},
			}
		}
		return &ldapv3.Change{
			Operation: ldapv3.ReplaceAttribute,
			Modification: ldapv3.PartialAttribute{Type: attr, Vals: []string{value}},
		}
	}
	changes := []ldapv3.Change{}
	for _, pair := range [][2]string{
		{"cn", e.Name}, {"sn", e.Name}, {"displayName", e.Name},
		{"uid", e.EmployeeNo}, {"employeeNumber", e.EmployeeNo},
		{"mail", e.Email}, {"mobile", e.Mobile},
		{"o", e.Company}, {"departmentNumber", e.Department},
		{"ou", e.Department}, {"title", e.Position},
	} {
		changes = append(changes, *replace(pair[0], pair[1]))
	}
	return changes
}

// addAttributes 新建条目时的完整属性集。
func (c *Client) addAttributes(e *store.Employee, active bool) []ldapv3.Attribute {
	attrs := []ldapv3.Attribute{
		{Type: attrObjectClass, Vals: []string{"top", "inetOrgPerson", "extensibleObject"}},
		{Type: "uid", Vals: []string{e.EmployeeNo}},
		{Type: "employeeNumber", Vals: []string{e.EmployeeNo}},
		{Type: "cn", Vals: []string{e.Name}},
		{Type: "sn", Vals: []string{e.Name}},
		{Type: "displayName", Vals: []string{e.Name}},
	}
	pairs := [][2]string{
		{"mail", e.Email}, {"mobile", e.Mobile}, {"o", e.Company},
		{"departmentNumber", e.Department}, {"ou", e.Department}, {"title", e.Position},
	}
	for _, p := range pairs {
		if strings.TrimSpace(p[1]) != "" {
			attrs = append(attrs, ldapv3.Attribute{Type: p[0], Vals: []string{p[1]}})
		}
	}
	if !active {
		attrs = append(attrs, ldapv3.Attribute{Type: attrNSAccountLock, Vals: []string{"TRUE"}})
	}
	return attrs
}

// Sync 按员工当前状态把档案同步到 LDAP。
// 返回动作名（create/update/disable/enable），供审计日志记录。
func (c *Client) Sync(e *store.Employee) (string, error) {
	if strings.TrimSpace(e.EmployeeNo) == "" {
		return "", fmt.Errorf("工号为空，无法同步")
	}
	active := e.EmploymentStatus != "离职"
	wantDN := c.entryDN(e.EmployeeNo, active)
	currentDN, err := c.findDN(e.EmployeeNo)
	if err != nil {
		return "", fmt.Errorf("查找 uid=%s 失败: %w", e.EmployeeNo, err)
	}

	// 不存在：按状态新建到对应 ou。
	if currentDN == "" {
		req := &ldapv3.AddRequest{DN: wantDN, Attributes: c.addAttributes(e, active)}
		if err := c.conn.Add(req); err != nil {
			return "create", fmt.Errorf("新建 LDAP 条目失败: %w", err)
		}
		return "create", nil
	}

	action := "update"
	// 在职/离职改变：先移动 DN，再改属性。顺序不可颠倒。
	if !strings.EqualFold(currentDN, wantDN) {
		superior := c.peopleDN
		if !active {
			superior = c.disabledDN
			action = "disable"
		} else {
			action = "enable"
		}
		req := &ldapv3.ModifyDNRequest{
			DN:           currentDN,
			NewRDN:       fmt.Sprintf("uid=%s", ldapv3.EscapeDN(e.EmployeeNo)),
			DeleteOldRDN: false,
			NewSuperior:  superior,
		}
		if err := c.conn.ModifyDN(req); err != nil {
			return action, fmt.Errorf("移动 LDAP 条目失败: %w", err)
		}
		currentDN = wantDN
	}

	mod := &ldapv3.ModifyRequest{DN: currentDN, Changes: profileAttributes(e)}
	// 离职加 nsAccountLock；复职删除该属性（不存在时忽略错误）。
	if !active {
		mod.Changes = append(mod.Changes, ldapv3.Change{
			Operation: ldapv3.AddAttribute,
			Modification: ldapv3.PartialAttribute{
				Type: attrNSAccountLock, Vals: []string{"TRUE"},
			},
		})
	} else {
		mod.Changes = append(mod.Changes, ldapv3.Change{
			Operation: ldapv3.DeleteAttribute,
			Modification: ldapv3.PartialAttribute{Type: attrNSAccountLock},
		})
	}
	if err := c.conn.Modify(mod); err != nil {
		// 复职时属性本就不存在属于正常情况，忽略 ObjectClassViolation/NoSuchAttribute。
		if active && (ldapv3.IsErrorWithCode(err, ldapv3.LDAPResultNoSuchAttribute) ||
			ldapv3.IsErrorWithCode(err, ldapv3.LDAPResultObjectClassViolation)) {
			return action, nil
		}
		return action, fmt.Errorf("修改 LDAP 属性失败: %w", err)
	}
	return action, nil
}

// SyncEmployees 用一条连接批量同步，返回成功数与逐条错误。
func (c *Client) SyncEmployees(employees []store.Employee) (int, []string) {
	ok, errs := 0, []string{}
	for i := range employees {
		action, err := c.Sync(&employees[i])
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", employees[i].EmployeeNo, err))
			continue
		}
		ok++
		_ = action
	}
	return ok, errs
}
