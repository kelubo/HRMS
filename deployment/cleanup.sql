-- 清理冒烟测试产生的数据。仅删除 TEST 前缀工号，不碰真实人员档案。
-- 员工按设计不允许通过 API 删除，清理只能走离线 SQL，且必须人工确认。
USE hrms;

SELECT employee_no, name FROM employees WHERE employee_no LIKE 'TEST-%';
SELECT employee_no, action, result, created_at FROM ldap_sync_log WHERE employee_no LIKE 'TEST-%';

DELETE FROM employees WHERE employee_no LIKE 'TEST-%';
DELETE FROM ldap_sync_log WHERE employee_no LIKE 'TEST-%';
