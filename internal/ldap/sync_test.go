package ldap

import (
	"strings"
	"testing"

	"hrms/internal/store"
)

func testClient() *Client {
	return &Client{
		baseDN:     "dc=vhengdata,dc=com",
		peopleDN:   "ou=People,dc=vhengdata,dc=com",
		disabledDN: "ou=Disabled,dc=vhengdata,dc=com",
	}
}

// IAM schema 定稿：DN 只含工号，公司/部门绝不进 DN。
func TestEntryDNShape(t *testing.T) {
	c := testClient()
	active := c.entryDN("10086", true)
	left := c.entryDN("10086", false)
	if active != "uid=10086,ou=People,dc=vhengdata,dc=com" {
		t.Fatalf("在职 DN 不符: %s", active)
	}
	if left != "uid=10086,ou=Disabled,dc=vhengdata,dc=com" {
		t.Fatalf("离职 DN 不符: %s", left)
	}
}

func TestAttributesUseCompanyAndDepartmentAsValues(t *testing.T) {
	c := testClient()
	e := &store.Employee{
		EmployeeNo: "10086", Name: "张三", Company: "公司A",
		Department: "研发部", Position: "工程师",
		Email: "zhangsan@example.com", Mobile: "13800000000",
	}
	attrs := c.addAttributes(e, false)
	got := map[string][]string{}
	for _, a := range attrs {
		got[a.Type] = a.Vals
	}
	checks := map[string]string{
		"uid": "10086", "employeeNumber": "10086", "cn": "张三", "sn": "张三",
		"displayName": "张三", "o": "公司A", "departmentNumber": "研发部",
		"ou": "研发部", "title": "工程师", "mail": "zhangsan@example.com",
		"mobile": "13800000000", "nsAccountLock": "TRUE",
	}
	for k, want := range checks {
		if len(got[k]) == 0 || got[k][0] != want {
			t.Fatalf("属性 %s: got %v, want %s", k, got[k], want)
		}
	}
	if !strings.Contains(strings.Join(got["objectClass"], ","), "inetOrgPerson") {
		t.Fatalf("objectClass 缺少 inetOrgPerson: %v", got["objectClass"])
	}
}
