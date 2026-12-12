<template>
  <div class="page">
    <h2>概览</h2>
    <div class="dashboard-grid">
      <el-card v-for="item in cards" :key="item.key" class="stat-card" @click="$router.push(item.path)">
        <div class="hint">{{ item.label }}</div>
        <div class="stat-value">{{ counts[item.key] || 0 }}</div>
      </el-card>
    </div>

    <el-card class="table-wrap" style="margin-top: 16px">
      <p>
        服务状态：
        <el-tag :type="health === 'ok' ? 'success' : 'danger'">{{ health }}</el-tag>
        LDAP 同步：
        <el-tag :type="counts.ldap_enabled ? 'success' : 'warning'">
          {{ counts.ldap_enabled ? '已启用' : '未启用' }}
        </el-tag>
      </p>
      <p class="hint">
        HRMS 是人事档案权威源：工号、姓名、公司、部门、岗位、邮箱、手机由此维护并同步到 LDAP；
        密码始终由 LDAP 管理，HRMS 不存、不读密码。离职只改状态并移出 ou=People，条目不删除。
      </p>
      <el-button type="primary" plain @click="$router.push('/employees')">去人员管理</el-button>
      <el-button type="success" plain @click="$router.push('/sync-logs')">查看同步状态</el-button>
    </el-card>
  </div>
</template>

<script>
import { api, msg } from '../api'

export default {
  name: 'Dashboard',
  data() {
    return {
      health: '检查中',
      counts: {},
      cards: [
        { key: 'total', label: '人员总数', path: '/employees' },
        { key: 'active', label: '在职', path: '/employees' },
        { key: 'left', label: '离职', path: '/employees' },
        { key: 'synced', label: '已同步 LDAP', path: '/sync-logs' },
        { key: 'failed', label: '同步失败', path: '/sync-logs' },
        { key: 'pending', label: '待同步', path: '/sync-logs' }
      ]
    }
  },
  async mounted() {
    try {
      const [health, counts] = await Promise.all([api.health(), api.dashboard()])
      this.health = health.status || 'ok'
      this.counts = counts || {}
    } catch (e) {
      this.$message.error(msg(e))
      this.health = '异常'
    }
  }
}
</script>
