-- HRMS 人力资源管理系统 · 建库脚本
-- 独立数据库 hrms，不触碰 CMDB / Assets / IPMS 的数据。
-- 字符集 utf8mb4，兼容 MySQL 8.0。

CREATE DATABASE IF NOT EXISTS `hrms`
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE `hrms`;

-- 员工档案：人事权威源。
-- employee_no 是唯一主键语义（对应 LDAP uid），一旦建档不可修改。
-- 不从 LDAP 复制密码，不存应用角色/权限。
CREATE TABLE IF NOT EXISTS `employees` (
  `id`               INT AUTO_INCREMENT PRIMARY KEY COMMENT '内部主键',
  `employee_no`      VARCHAR(32) NOT NULL COMMENT '工号，对应 LDAP uid，建档后不可改',
  `name`             VARCHAR(64) NOT NULL COMMENT '姓名（中文不拆姓，对应 cn/sn/displayName）',
  `company`          VARCHAR(128) DEFAULT NULL COMMENT '公司，对应 LDAP o；不进 DN',
  `department`       VARCHAR(128) DEFAULT NULL COMMENT '部门，对应 LDAP ou + departmentNumber；不进 DN',
  `position`         VARCHAR(128) DEFAULT NULL COMMENT '岗位，对应 LDAP title',
  `email`            VARCHAR(128) DEFAULT NULL COMMENT '邮箱，对应 LDAP mail',
  `mobile`           VARCHAR(32)  DEFAULT NULL COMMENT '手机，对应 LDAP mobile',
  `employment_status` VARCHAR(16) NOT NULL DEFAULT '在职' COMMENT '在职状态：在职 / 离职',
  `hire_date`        DATE DEFAULT NULL COMMENT '入职日期，HR 权威，不同步到 LDAP',
  `separation_date`  DATE DEFAULT NULL COMMENT '离职日期，HR 权威，不同步到 LDAP',
  `remark`           VARCHAR(500) DEFAULT NULL COMMENT '备注',
  `ldap_synced_at`   DATETIME DEFAULT NULL COMMENT '最近一次成功同步到 LDAP 的时间',
  `ldap_sync_status` VARCHAR(16) NOT NULL DEFAULT 'pending' COMMENT '同步状态：pending/synced/failed/disabled',
  `created_at`       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY `uk_employee_no` (`employee_no`),
  KEY `idx_status` (`employment_status`),
  KEY `idx_company_dept` (`company`, `department`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='员工人事档案（权威源）';

-- LDAP 同步日志：每次同步尝试都留痕，失败可重试、可审计。
CREATE TABLE IF NOT EXISTS `ldap_sync_log` (
  `id`          BIGINT AUTO_INCREMENT PRIMARY KEY,
  `employee_no` VARCHAR(32) DEFAULT NULL COMMENT '工号',
  `action`      VARCHAR(32) NOT NULL COMMENT 'create/update/disable/enable/reconcile',
  `result`      VARCHAR(16) NOT NULL COMMENT 'success/failed',
  `message`     TEXT COMMENT '失败原因或同步详情',
  `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY `idx_employee_no` (`employee_no`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='LDAP 同步审计日志';
