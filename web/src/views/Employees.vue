<template>
  <div class="page">
    <div class="toolbar">
      <h2>人员管理</h2>
      <el-input
        v-model="filters.q"
        class="wide-input"
        clearable
        placeholder="工号 / 姓名 / 公司 / 部门 / 岗位 / 邮箱"
        @keyup.enter="load(1)"
      />
      <el-select v-model="filters.status" clearable placeholder="状态" style="width: 110px">
        <el-option label="在职" value="在职" />
        <el-option label="离职" value="离职" />
      </el-select>
      <el-input v-model="filters.company" class="filter-input" clearable placeholder="公司" />
      <el-button type="primary" @click="load(1)">查询</el-button>
      <el-button @click="resetFilters">重置</el-button>
      <el-button type="success" @click="openCreate">新增人员</el-button>
    </div>

    <el-card class="table-wrap">
      <el-table :data="items" v-loading="loading" size="small" border style="width: 100%">
        <el-table-column prop="employee_no" label="工号" width="100" />
        <el-table-column prop="name" label="姓名" width="100" />
        <el-table-column prop="company" label="公司" min-width="110" />
        <el-table-column prop="department" label="部门" min-width="110" />
        <el-table-column prop="position" label="岗位" min-width="100" />
        <el-table-column prop="email" label="邮箱" min-width="160" />
        <el-table-column prop="mobile" label="手机" width="120" />
        <el-table-column label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.employment_status === '在职' ? 'success' : 'info'" size="small">
              {{ row.employment_status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="LDAP" width="90">
          <template #default="{ row }">
            <el-tag :type="syncTagType(row.ldap_sync_status)" size="small">
              {{ row.ldap_sync_status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button type="text" @click="openEdit(row)">编辑</el-button>
            <el-button type="text" :loading="syncingId === row.id" @click="syncOne(row)">
              同步 LDAP
            </el-button>
          </template>
        </el-table-column>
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

    <el-dialog v-model="dialog" :title="editingId ? '编辑人员' : '新增人员'" width="620px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
        <el-form-item label="工号" prop="employee_no">
          <el-input v-model="form.employee_no" :disabled="!!editingId" placeholder="工号即 LDAP uid，建档后不可改" />
        </el-form-item>
        <el-form-item label="姓名" prop="name">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="公司">
          <el-input v-model="form.company" placeholder="存 LDAP o 属性，不进 DN" />
        </el-form-item>
        <el-form-item label="部门">
          <el-input v-model="form.department" placeholder="存 LDAP ou / departmentNumber，不进 DN" />
        </el-form-item>
        <el-form-item label="岗位">
          <el-input v-model="form.position" placeholder="存 LDAP title" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="form.email" />
        </el-form-item>
        <el-form-item label="手机">
          <el-input v-model="form.mobile" />
        </el-form-item>
        <el-form-item label="在职状态">
          <el-select v-model="form.employment_status" style="width: 160px" @change="onStatusChange">
            <el-option label="在职" value="在职" />
            <el-option label="离职" value="离职" />
          </el-select>
          <span class="hint" style="margin-left: 10px">离职会自动移出 LDAP ou=People</span>
        </el-form-item>
        <el-form-item label="入职日期">
          <el-date-picker v-model="form.hire_date" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" />
        </el-form-item>
        <el-form-item label="离职日期">
          <el-date-picker v-model="form.separation_date" type="date" value-format="YYYY-MM-DD" placeholder="选择日期" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { api, msg } from '../api'

const emptyForm = () => ({
  employee_no: '',
  name: '',
  company: '',
  department: '',
  position: '',
  email: '',
  mobile: '',
  employment_status: '在职',
  hire_date: '',
  separation_date: '',
  remark: ''
})

export default {
  name: 'Employees',
  data() {
    return {
      items: [],
      total: 0,
      page: 1,
      size: 20,
      loading: false,
      saving: false,
      syncingId: 0,
      dialog: false,
      editingId: 0,
      form: emptyForm(),
      filters: { q: '', status: '', company: '' },
      rules: {
        employee_no: [{ required: true, message: '请输入工号', trigger: 'blur' }],
        name: [{ required: true, message: '请输入姓名', trigger: 'blur' }]
      }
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
        const data = await api.employees.list({
          q: this.filters.q,
          status: this.filters.status,
          company: this.filters.company,
          limit: this.size,
          offset: (this.page - 1) * this.size
        })
        this.items = data.items || []
        this.total = data.total || 0
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    resetFilters() {
      this.filters = { q: '', status: '', company: '' }
      this.load(1)
    },
    syncTagType(status) {
      if (status === 'synced' || status === 'disabled') return 'success'
      if (status === 'failed') return 'danger'
      return 'warning'
    },
    openCreate() {
      this.editingId = 0
      this.form = emptyForm()
      this.dialog = true
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    openEdit(row) {
      this.editingId = row.id
      this.form = { ...emptyForm(), ...row }
      this.dialog = true
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    onStatusChange(value) {
      if (value === '离职' && !this.form.separation_date) {
        this.form.separation_date = new Date().toISOString().slice(0, 10)
      }
      if (value === '在职') {
        this.form.separation_date = ''
      }
    },
    submit() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.saving = true
        try {
          let data
          if (this.editingId) {
            data = await api.employees.update(this.editingId, this.form)
          } else {
            data = await api.employees.create(this.form)
          }
          if (data && data.ldap_warning) {
            this.$message.warning('档案已保存，但 LDAP 同步失败：' + data.ldap_warning)
          } else {
            this.$message.success('已保存并同步 LDAP')
          }
          this.dialog = false
          this.load(this.page)
        } catch (e) {
          this.$message.error(msg(e))
        } finally {
          this.saving = false
        }
      })
    },
    async syncOne(row) {
      this.syncingId = row.id
      try {
        const data = await api.employees.sync(row.id)
        if (data && data.ldap_warning) {
          this.$message.warning('同步失败：' + data.ldap_warning)
        } else {
          this.$message.success('已同步到 LDAP')
        }
        this.load(this.page)
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.syncingId = 0
      }
    }
  }
}
</script>
