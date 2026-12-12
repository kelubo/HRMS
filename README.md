# HRMS · 人力资源管理系统

只实现**人员管理**与 **LDAP 对接**，不复杂化。按 IAM 三阶段规划，HRMS 是阶段 C 的**人事档案权威源**。

> 核心边界：**LDAP 管你是谁，HRMS 管你的档案；密码始终在 LDAP，权限始终在应用本地。**

---

## 1. 目录结构

```
HRMS/
├── cmd/hrmsd/            # 后端入口（含 -hash-password 工具）
├── internal/
│   ├── config/           # YAML 配置
│   ├── auth/             # PBKDF2 本地登录 + 会话（与 Assets/IPMS 同构）
│   ├── store/            # MySQL 员工档案 / 同步日志
│   ├── ldap/             # LDAP 客户端 + HR→LDAP 同步（核心）
│   └── api/              # HTTP JSON API
├── configs/
│   ├── config.yaml.example   # 模板（入库）
│   └── config.yaml           # 真实配置（不入库，含 DSN/LDAP 口令）
├── deployment/
│   ├── mysql/init.sql        # hrms 独立库
│   ├── nginx/hrms.conf       # Nginx location 片段
│   ├── linux/                # start.sh + systemd 单元
│   ├── smoketest.py          # 真机 HTTP 冒烟测试
│   └── cleanup.sql           # 清理 TEST- 前缀测试数据
├── web/                      # Vue3 + Element Plus 前端（服务器 yarn build）
└── docs/LDAP对接设计.md      # 字段映射、同步规则、边界
```

## 2. 快速开始

### 2.1 建库

在 MySQL 执行 `deployment/mysql/init.sql`（只创建 `hrms` 库，不动 CMDB/Assets/IPMS 的库）。

### 2.2 配置

```bash
cp configs/config.yaml.example configs/config.yaml
# 填 mysql.dsn、LDAP 连接参数；生成登录口令哈希：
go run ./cmd/hrmsd -hash-password   # 按提示输入明文，输出哈希粘贴到 auth.users[0].password_hash
```

**安全约定**：`config.yaml` 含 DSN 与 LDAP 口令，已加入 `.gitignore`，绝不入库。
LDAP 写账号必须是 `cn=hr-writer,...`（仅 People/Disabled 写权限），**不能用 `cn=admin`**。

### 2.3 后端

```bash
go build -o bin/hrmsd ./cmd/hrmsd
./deployment/linux/start.sh
```

默认监听 `127.0.0.1:8087`。systemd 单元见 `deployment/linux/hrmsd.service`。

### 2.4 前端（在服务器构建，约定）

```bash
cd web
yarn install && yarn build
cp -r dist/* /opt/hrms/web/
```

Vite `base: '/hrms/'`、`assetsDir: ''`，产物为扁平的 `index.html` + `index-xxx.js/css`。

### 2.5 Nginx

把 `deployment/nginx/hrms.conf` 复制到 `/etc/nginx/snippets/hrms.conf`，
在 Ubuntu 默认站点 `/etc/nginx/sites-enabled/default` 的 server 块内加一行：

```nginx
include /etc/nginx/snippets/hrms.conf;
```

`nginx -t && nginx -s reload`。访问 `http://192.168.4.19/hrms/`。

与其余系统的路由/端口：CMDB `/cmdb/`→8089、Assets `/assets/`→8085、IPMS `/ipms/`→8086、HRMS `/hrms/`→8087。

## 3. LDAP 对接

按 `IAM/docs/schema设计.md` 定稿实现：

- DN 恒为 `uid=<工号>,ou=People|Disabled,dc=vhengdata,dc=com`，**公司/部门只进属性，永不进 DN**
- 工号（`uid`/`employeeNumber`）建档后不可改；`o`=公司、`ou`+`departmentNumber`=部门、`title`=岗位、`mail`/`mobile`=邮箱手机
- `objectClass`: `top` + `inetOrgPerson` + `extensibleObject`（后者仅承载 `nsAccountLock`）
- 新建在职员工→写入 `ou=People`；离职→`ldapmodrdn` 移到 `ou=Disabled` 并加 `nsAccountLock: TRUE`；复职反向操作
- **不删除任何 LDAP 或 HRMS 记录**，不用 HRMS 改密码

同步失败不回滚本地档案，只写 `ldap_sync_log` 并把记录标为 `failed`，可在页面上"同步 LDAP"重试，
或用"全量对账"逐条重放。**LDAP 故障不阻塞 HR 业务**。

首次上线前需在 LDAP 上建 `cn=hr-writer,ou=ServiceAccounts,...` 并授予 `ou=People`/`ou=Disabled` 写权限。

## 4. 接口

统一前缀 `/hrms/api/v1/`：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 健康检查 |
| GET | `/auth/status` | 认证状态 |
| POST | `/auth/login` | 登录 |
| POST | `/auth/logout` | 退出 |
| GET | `/dashboard` | 概览统计 |
| GET | `/employees?q=&status=&company=&limit=&offset=` | 人员列表（分页） |
| POST | `/employees` | 新建人员 + 自动同步 LDAP |
| GET | `/employees/{id}` | 人员详情 |
| PUT | `/employees/{id}` | 修改档案 + 自动同步 LDAP（工号不可改） |
| POST | `/employees/{id}/sync` | 手动重同步单条 |
| POST | `/ldap/test` | 测试 LDAP 连接与 bind |
| POST | `/ldap/sync-all` | 全量对账 |
| GET | `/ldap/logs` | 同步日志 |

## 5. 验证状态

- `go build` / `go vet` / `go test`：通过（含 DN 形状与属性映射单测）
- 前端 `npm install && npm run build`：通过（产物扁平化正确）
- **真机端到端未跑**——按约定不私自动生产数据库与 LDAP

真机测试：`HRMS_PASSWORD='口令' python3 deployment/smoketest.py --base-url http://192.168.4.19/hrms/api/v1`

## 6. 与其他系统的关系

- **不修改 CMDB 代码，不连接生产库**；CMDB 的 `employees` 表暂保留
- 后续阶段 C 收尾时：清空 CMDB `employees` 的档案字段，只留工号关联；反查人员走 HRMS API，不直连库
- 应用登录仍由各自系统负责；LDAP 只做身份与认证，权限不进 LDAP 也不进 HRMS
