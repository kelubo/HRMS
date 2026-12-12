# HRMS · 人员管理与 LDAP 对接设计

> 日期：2026年12月12日
> 依据：`IAM/docs/架构设计.md`、`IAM/docs/schema设计.md`（阶段 C：HR 成为人事权威源）
> 原则：**LDAP 管你是谁，HR 管你的档案；权限绝不进 LDAP。**

---

## 1. 职责边界

| 数据 | 权威源 | 说明 |
|---|---|---|
| 工号 / 姓名 / 公司 / 部门 / 岗位 / 邮箱 / 手机 | **HRMS** | 建档、调岗、离职在这里改，推给 LDAP |
| 密码 | **LDAP** | HRMS 不存、不生成、不读取密码 |
| 应用角色 / 权限 | **各应用本地** | 不进 LDAP，也不进 HRMS |
| 入职 / 离职日期、备注 | **HRMS** | 人事档案，不同步到 LDAP |
| 账号启停 | **LDAP 执行、HRMS 触发** | 离职=移出 `ou=People` + 锁定，不删条目 |

**HRMS 不复制 LDAP 密码，LDAP 不存入职日期。两边只共享"身份字段"。**

## 2. DN 与属性映射（沿用 IAM schema 定稿）

DN 形状**永远固定**，与公司、部门无关：

```
在职：uid=<工号>,ou=People,dc=vhengdata,dc=com
离职：uid=<工号>,ou=Disabled,dc=vhengdata,dc=com
```

| HRMS 字段 | LDAP 属性 | 备注 |
|---|---|---|
| `employee_no` | `uid` + `employeeNumber` | 不可变主键，纯数字 |
| `name` | `cn` / `sn` / `displayName` | 中文姓名不拆姓 |
| `email` | `mail` | |
| `mobile` | `mobile` | |
| `company` | `o` | 公司用属性区分，**不建公司 ou** |
| `department` | `departmentNumber` + `ou`（成员属性） | 部门常变，**不进 DN** |
| `position` | `title` | |
| `employment_status` | 所在 ou + `nsAccountLock` | 见第 4 节 |
| `hire_date` / `separation_date` / `remark` | — | 不同步 |

`objectClass`：`top` + `inetOrgPerson` + `extensibleObject`
（`extensibleObject` 仅为承载 `nsAccountLock`；若服务器已装 nsAccount schema 可替换）

## 3. 同步触发规则

| HRMS 操作 | LDAP 动作 | 失败处理 |
|---|---|---|
| 新建员工（在职） | `ldapadd` 到 `ou=People` | 本地照常保存，记 failed 日志，可手动重试 |
| 修改姓名/公司/部门/岗位/邮箱/手机 | `ldapmodify` 改属性（DN 不动） | 同上 |
| 修改工号 | **禁止**（接口直接拒绝） | — |
| 状态：在职 → 离职 | `ldapmodrdn` 移到 `ou=Disabled`，再加 `nsAccountLock: TRUE` | 同上 |
| 状态：离职 → 在职 | 移回 `ou=People`，删除 `nsAccountLock` | 同上 |
| 删除员工 | **不提供**（离职即停用，条目永久保留） | — |
| 手动"同步到 LDAP" | 按当前状态重放 create/update/disable | 用于故障恢复 |
| "全量对账" | 逐个比对并同步所有在职/离职员工 | 运维入口，业空闲时跑 |

**关键：LDAP 故障不能阻塞 HR 业务。** 所有同步失败都只记日志，本地事务已提交。
这是"权威源可离线工作"的要求——与 UPS 编排不依赖在线认证同源。

## 4. 离职禁用的顺序（不能颠倒）

1. `ldapmodrdn` 把条目从 `ou=People` 移到 `ou=Disabled`（DN 变了，uid 不变）
2. 给条目加 `nsAccountLock: TRUE`
3. 各应用登录搜索 base 只指 `ou=People` → 离职用户物理不可见

**不从 LDAP 删条目**：历史工单、资产领用记录都关联 uid，删了就断链。
HRMS 也不删员工记录——`employment_status='离职'` + `separation_date` 即终态。

> 注：IAM schema 里写的"密码前加 `!`"由 LDAP 管理员执行（HRMS 不持有密码）。
> 单靠"移出 People + nsAccountLock"已足以让所有应用登录失效。

## 5. 服务账号

写操作用 `cn=hr-writer,ou=ServiceAccounts,dc=vhengdata,dc=com`（阶段 C 启用）。
**绝不把 `cn=admin` 的密码写进 HRMS 配置**；配置只放 hr-writer 的 DN 与口令，且仅存本地、不进 git。

当前 LDAP 仅 `ldap://`、无 TLS：只传属性可读；**初始密码设置不要走这个通道**，
仍由管理员在服务器上用 `ldapi:///` 或 `slappasswd` 处理。这一步不影响 HRMS 上线，
因为 HRMS 根本不碰密码。

## 6. 接口一览

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/hrms/api/v1/auth/login` | 本地账号登录（与 Assets/IPMS 同构） |
| GET | `/hrms/api/v1/employees` | 分页/搜索/过滤（q/status/company/department） |
| POST | `/hrms/api/v1/employees` | 新建员工 + 自动同步 LDAP |
| PUT | `/hrms/api/v1/employees/{id}` | 修改档案 + 自动同步 LDAP（工号不可改） |
| POST | `/hrms/api/v1/employees/{id}/sync` | 手动重同步单条 |
| POST | `/hrms/api/v1/ldap/test` | 用配置的 hr-writer 账号 bind 测试 |
| POST | `/hrms/api/v1/ldap/sync-all` | 全量对账 |
| GET | `/hrms/api/v1/ldap/logs` | 同步日志 |
| GET | `/hrms/api/v1/dashboard` | 概览统计 |

## 7. 与 CMDB 的关系（暂不做的部分）

CMDB 的 `employees` 表暂不动。后续阶段 C 收尾时：
- `CMDB.employees` 清空字段，只保留 `employee_no`（或 `uid`）用于关联；
- 按编号/工号反查人员信息走 HRMS API，不直连库；
- 迁移脚本与 Assets 一样只允许在离线脚本中跨库，运行时只走 API。

**本次不迁移 CMDB 数据、不修改 CMDB 代码、不连接生产库。**
