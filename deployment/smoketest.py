#!/usr/bin/env python3
"""HRMS 真机冒烟测试：全部走 HTTP API，不直连数据库。

用法：
    HRMS_PASSWORD='你的口令' python3 smoketest.py --base-url http://192.168.4.19/hrms/api/v1

测试工号用 TEST- 前缀，结束后用 deployment/cleanup.sql 离线清理。
本脚本不自动删除员工（按设计员工记录不提供删除接口）。
"""

import argparse
import getpass
import json
import os
import sys
import time
import urllib.error
import urllib.request


class Client:
    def __init__(self, base_url):
        self.base = base_url.rstrip('/')
        self.token = ''

    def request(self, method, path, body=None):
        url = self.base + path
        data = json.dumps(body, ensure_ascii=False).encode('utf-8') if body is not None else None
        headers = {'Content-Type': 'application/json'}
        if self.token:
            headers['Authorization'] = 'Bearer ' + self.token
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=15) as resp:
                raw = resp.read().decode('utf-8')
                return resp.status, (json.loads(raw) if raw else {})
        except urllib.error.HTTPError as e:
            raw = e.read().decode('utf-8', 'replace')
            try:
                return e.code, json.loads(raw)
            except Exception:
                return e.code, {'error': raw}

    def get(self, path):
        return self.request('GET', path)

    def post(self, path, body=None):
        return self.request('POST', path, body if body is not None else {})

    def put(self, path, body=None):
        return self.request('PUT', path, body if body is not None else {})


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--base-url', default='http://127.0.0.1/hrms/api/v1')
    ap.add_argument('--username', default='admin')
    ap.add_argument('--password', default=os.environ.get('HRMS_PASSWORD', ''))
    args = ap.parse_args()
    password = args.password or getpass.getpass('HRMS 口令：')

    c = Client(args.base_url)
    checks = []

    def check(name, cond, extra=''):
        checks.append((name, bool(cond)))
        print(('[PASS] ' if cond else '[FAIL] ') + name + ((' ' + str(extra)) if not cond else ''))

    status, health = c.get('/health')
    check('健康检查', status == 200 and health.get('status') == 'ok', health)
    if status != 200:
        print('服务不可达，终止后续测试')
        return 1

    status, auth = c.get('/auth/status')
    check('认证状态可查询', status == 200, auth)
    if auth.get('enabled'):
        status, login = c.post('/auth/login', {'username': args.username, 'password': password})
        ok = status == 200 and bool(login.get('token'))
        check('登录取得令牌', ok, login)
        if ok:
            c.token = login['token']
        else:
            return 1

    status, dashboard = c.get('/dashboard')
    check('概览统计', status == 200 and 'total' in dashboard, dashboard)

    no = 'TEST-' + time.strftime('%Y%m%d%H%M%S')
    payload = {
        'employee_no': no, 'name': '冒烟测试', 'company': '测试公司',
        'department': '测试部', 'position': '测试员',
        'email': 'smoke@example.com', 'mobile': '13800000000',
        'employment_status': '在职', 'hire_date': time.strftime('%Y-%m-%d'),
    }
    status, created = c.post('/employees', payload)
    eid = created.get('id') if isinstance(created, dict) else None
    check('新建员工', status == 200 and bool(eid), created)

    if eid:
        status, got = c.get(f'/employees/{eid}')
        check('按 ID 查询员工', status == 200 and got.get('employee_no') == no, got)

        status, updated = c.put(f'/employees/{eid}', {
            'position': '测试工程师', 'department': '研发测试部',
        })
        check('修改员工档案', status == 200, updated)

        status, sync = c.post(f'/employees/{eid}/sync')
        check('单条同步 LDAP 接口可达', status == 200, sync)
        if isinstance(sync, dict) and sync.get('ldap_warning'):
            print('  提示：LDAP 未成功同步（未启用或连接失败）：' + str(sync['ldap_warning']))

        status, logs = c.get('/ldap/logs')
        check('同步日志接口', status == 200 and 'items' in logs, logs)

    failed = [name for name, ok in checks if not ok]
    print(f'\n结果：{len(checks) - len(failed)} 通过，{len(failed)} 失败')
    if failed:
        print('失败项：' + '、'.join(failed))
        return 1
    print(f'清理提示：测试工号 {no}，请按需执行 deployment/cleanup.sql')
    return 0


if __name__ == '__main__':
    sys.exit(main())
