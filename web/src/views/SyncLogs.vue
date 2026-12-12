<template>
  <div class="page">
    <div class="toolbar">
      <h2>LDAP 同步</h2>
      <el-button :loading="testing" @click="testConnection">测试连接</el-button>
      <el-button type="warning" :loading="reconciling" @click="confirmReconcile">全量对账</el-button>
      <span class="hint">对账会逐条重放所有在职/离职员工的当前状态，建议在业务空闲时执行</span>
    </div>

    <el-alert
      v-if="testResult"
      :title="testResult"
      :type="testOk ? 'success' : 'error'"
      show-icon
      style="margin-bottom: 16px"
    />

    <el-card class="table-wrap">
      <el-table :data="logs" v-loading="loading" size="small" border style="width: 100%">
        <el-table-column prop="created_at" label="时间" width="180" />
        <el-table-column prop="employee_no" label="工号" width="110" />
        <el-table-column prop="action" label="动作" width="110">
          <template #default="{ row }">
            <el-tag size="small">{{ row.action }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="结果" width="90">
          <template #default="{ row }">
            <el-tag :type="row.result === 'success' ? 'success' : 'danger'" size="small">
              {{ row.result }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="message" label="详情" min-width="320" />
      </el-table>
      <div style="margin-top: 12px; text-align: right">
        <el-pagination
          background
          layout="total, prev, pager, next"
          :total="total"
          :page-size="size"
          :current-page="page"
          @current-change="load"
        />
      </div>
    </el-card>
  </div>
</template>

<script>
import { api, msg } from '../api'

export default {
  name: 'SyncLogs',
  data() {
    return {
      logs: [],
      total: 0,
      page: 1,
      size: 20,
      loading: false,
      testing: false,
      reconciling: false,
      testResult: '',
      testOk: false
    }
  },
  mounted() {
    this.load(1)
  },
  methods: {
    async load(page) {
      this.page = page || 1
      this.loading = true
      try {
        const data = await api.ldap.logs({ limit: this.size, offset: (this.page - 1) * this.size })
        this.logs = data.items || data || []
        this.total = data.total || this.logs.length
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    async testConnection() {
      this.testing = true
      try {
        const data = await api.ldap.test()
        this.testOk = true
        this.testResult = data.message || 'LDAP 连接与 bind 成功'
      } catch (e) {
        this.testOk = false
        this.testResult = 'LDAP 连接失败：' + msg(e)
      } finally {
        this.testing = false
      }
    },
    confirmReconcile() {
      this.$confirm('将按 HRMS 当前档案重放全部员工的 LDAP 状态，确定继续吗？', '全量对账', {
        type: 'warning'
      }).then(() => this.reconcile()).catch(() => {})
    },
    async reconcile() {
      this.reconciling = true
      try {
        const data = await api.ldap.syncAll()
        const errors = data.errors || []
        if (errors.length) {
          this.$message.warning(`完成：成功 ${data.success || 0} 条，失败 ${errors.length} 条`)
        } else {
          this.$message.success(`全量对账完成，成功 ${data.success || 0} 条`)
        }
        this.load(1)
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.reconciling = false
      }
    }
  }
}
</script>
