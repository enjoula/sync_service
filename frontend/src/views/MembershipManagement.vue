<template>
  <div class="membership-management">
    <el-card v-if="isSuper" class="switch-card" shadow="hover">
      <div class="switch-row">
        <div>
          <div class="switch-title">会员功能总开关</div>
          <div class="switch-desc">
            关闭后：播放不再校验会员/购买；开通、兑换、内容购买不可用。打开后恢复访问档鉴权。仅超级管理员可见。
          </div>
        </div>
        <el-switch
          v-model="featureEnabled"
          :loading="featureSaving"
          :disabled="!featureReady"
          inline-prompt
          active-text="开"
          inactive-text="关"
          @change="toggleFeature"
        />
      </div>
    </el-card>

    <el-card class="search-card" shadow="hover">
      <el-form :inline="true" :model="searchForm" class="search-form" size="small" @submit.prevent>
        <el-form-item label="兑换码">
          <el-input v-model="searchForm.code" clearable placeholder="精确匹配" style="width: 160px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="套餐">
          <el-select v-model="searchForm.plan_code" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="p in plans" :key="p.code" :label="`${p.name} (${p.code})`" :value="p.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="渠道">
          <el-input v-model="searchForm.channel" clearable placeholder="渠道备注" style="width: 140px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="searchForm.status" clearable placeholder="全部" style="width: 120px">
            <el-option label="正常" value="active" />
            <el-option label="已作废" value="revoked" />
          </el-select>
        </el-form-item>
        <el-form-item label="兑换">
          <el-select v-model="searchForm.is_bound" clearable placeholder="全部" style="width: 120px">
            <el-option label="未兑换" value="0" />
            <el-option label="已兑换" value="1" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" size="small" @click="search">搜索</el-button>
          <el-button size="small" @click="resetSearch">重置</el-button>
          <el-button v-if="isSuper" type="success" size="small" @click="openGenerate">批量生成</el-button>
          <el-button v-if="canWrite" type="warning" size="small" @click="openRedeem()">代用户兑换</el-button>
          <el-button
            v-if="isSuper"
            type="danger"
            size="small"
            plain
            :disabled="selectedIds.length === 0"
            @click="revokeSelected"
          >
            作废选中
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card class="list-card" shadow="hover">
      <div class="list-card-stretch">
        <div ref="memberContainerRef" class="table-scroll">
          <el-table
            :data="list"
            class="member-list-table"
            border
            :fit="false"
            allow-drag-last-column
            height="100%"
            v-loading="loading"
            :style="memberTableStyle"
            @selection-change="onSelectionChange"
            @header-dragend="onMemberColDragEnd"
          >
            <el-table-column v-if="isSuper" type="selection" width="44" :selectable="rowSelectable" />
            <el-table-column prop="id" label="ID" :width="memberColWidth('id', 72)" />
            <el-table-column prop="code" label="兑换码" :width="memberColWidth('code', 140)" show-overflow-tooltip />
            <el-table-column prop="plan_code" label="套餐" :width="memberColWidth('plan_code', 110)" />
            <el-table-column prop="duration_days" label="天数" :width="memberColWidth('duration_days', 72)" align="center" />
            <el-table-column prop="redeem_deadline" label="兑换截止" :width="memberColWidth('redeem_deadline', 170)" />
            <el-table-column prop="channel" label="渠道" :width="memberColWidth('channel', 110)" show-overflow-tooltip />
            <el-table-column column-key="status" label="状态" :width="memberColWidth('status', 88)" align="center">
              <template #default="{ row }">
                <el-tag size="small" :type="row.status === 'active' ? 'success' : 'info'">
                  {{ row.status === 'active' ? '正常' : '已作废' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column column-key="is_bound" label="兑换" :width="memberColWidth('is_bound', 88)" align="center">
              <template #default="{ row }">
                <el-tag size="small" :type="row.is_bound ? 'warning' : 'primary'" effect="plain">
                  {{ row.is_bound ? '已兑换' : '未兑换' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="bound_user_id" label="兑换用户" :width="memberColWidth('bound_user_id', 120)" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.bound_user_id || '—' }}
              </template>
            </el-table-column>
            <el-table-column prop="bound_at" label="兑换时间" :width="memberColWidth('bound_at', 170)">
              <template #default="{ row }">
                {{ row.bound_at || '—' }}
              </template>
            </el-table-column>
            <el-table-column prop="issued_by_admin_name" label="签发人" :width="memberColWidth('issued_by_admin_name', 110)" show-overflow-tooltip />
            <el-table-column prop="created_at" label="生成时间" :width="memberColWidth('created_at', 170)" />
            <el-table-column
              v-if="canWrite || isSuper"
              column-key="actions"
              label="操作"
              :width="memberColWidth('actions', 140)"
              fixed="right"
              align="center"
            >
              <template #default="{ row }">
                <template v-if="rowSelectable(row)">
                  <el-button v-if="canWrite" link type="primary" size="small" @click="openRedeem(row)">代兑</el-button>
                  <el-button v-if="isSuper" link type="danger" size="small" @click="revokeOne(row)">作废</el-button>
                </template>
                <span v-else class="muted">—</span>
              </template>
            </el-table-column>
          </el-table>
        </div>
        <div class="pagination">
          <el-pagination
            v-model:current-page="pagination.page"
            v-model:page-size="pagination.pageSize"
            :page-sizes="[20, 50, 100]"
            class="admin-pagination"
            layout="total, sizes, prev, pager, next"
            :total="pagination.total"
            @size-change="loadList"
            @current-change="loadList"
          />
        </div>
      </div>
    </el-card>

    <el-dialog v-model="generateVisible" title="批量生成兑换码" width="480px" destroy-on-close>
      <el-form :model="generateForm" label-width="108px" size="default">
        <el-form-item label="套餐" required>
          <el-select v-model="generateForm.plan_code" placeholder="选择套餐" style="width: 100%">
            <el-option
              v-for="p in plans"
              :key="p.code"
              :label="`${p.name} / ${p.duration_days}天 / ¥${p.price}`"
              :value="p.code"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="生成数量" required>
          <el-input-number v-model="generateForm.count" :min="1" :max="500" style="width: 100%" />
        </el-form-item>
        <el-form-item label="兑换截止" required>
          <el-date-picker
            v-model="generateForm.redeem_deadline"
            type="datetime"
            value-format="YYYY-MM-DD HH:mm:ss"
            placeholder="过期后不可兑换"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="渠道备注">
          <el-input v-model="generateForm.channel" placeholder="如活动渠道、合作方" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="generateForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="generateVisible = false">取消</el-button>
        <el-button type="primary" :loading="generating" @click="submitGenerate">生成</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="resultVisible" title="生成结果" width="560px">
      <p class="result-tip">已生成 {{ generatedCodes.length }} 个兑换码（明文，请妥善保管）</p>
      <el-input
        type="textarea"
        :rows="12"
        readonly
        :model-value="generatedCodes.join('\n')"
      />
      <template #footer>
        <el-button @click="copyGenerated">复制全部</el-button>
        <el-button type="primary" @click="resultVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="redeemVisible" title="代用户兑换" width="480px" destroy-on-close>
      <el-form :model="redeemForm" label-width="96px" size="default">
        <el-form-item label="兑换码" required>
          <el-input v-model="redeemForm.code" placeholder="输入或从列表代兑带入" clearable />
        </el-form-item>
        <el-form-item label="用户ID" required>
          <el-input v-model="redeemForm.user_id" placeholder="仅支持用户ID" clearable />
        </el-form-item>
        <p class="redeem-hint">将按兑换码绑定该用户并顺延会员时长；已使用/作废/过期码不可兑换。</p>
      </el-form>
      <template #footer>
        <el-button @click="redeemVisible = false">取消</el-button>
        <el-button type="primary" :loading="redeeming" @click="submitRedeem">确认兑换</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTableColumnWidths } from '../composables/useTableColumnWidths'

const props = defineProps({
  canWrite: { type: Boolean, default: false },
  isSuper: { type: Boolean, default: false }
})

const {
  colWidth: memberColWidth,
  onHeaderDragEnd: onMemberColDragEnd,
  containerRef: memberContainerRef,
  tableStyle: memberTableStyle
} = useTableColumnWidths('membership-redeem-list', {
  extraFixedWidth: computed(() => (props.isSuper ? 44 : 0))
})

const loading = ref(false)
const list = ref([])
const plans = ref([])
const selectedIds = ref([])
const generateVisible = ref(false)
const generating = ref(false)
const resultVisible = ref(false)
const generatedCodes = ref([])
const redeemVisible = ref(false)
const redeeming = ref(false)
const featureEnabled = ref(true)
const featureSaving = ref(false)
const featureReady = ref(false)

const redeemForm = reactive({
  code: '',
  user_id: ''
})

const searchForm = reactive({
  code: '',
  plan_code: '',
  channel: '',
  status: '',
  is_bound: ''
})

const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0
})

const generateForm = reactive({
  plan_code: '',
  count: 10,
  redeem_deadline: '',
  channel: '',
  remark: ''
})

const rowSelectable = (row) => row.status === 'active' && !row.is_bound

const onSelectionChange = (rows) => {
  selectedIds.value = rows.map((r) => r.id)
}

const loadPlans = async () => {
  try {
    const res = await axios.get('/admin/membership/plans')
    if (res.data?.code === 0) {
      plans.value = res.data.data?.list || []
    }
  } catch {
    plans.value = []
  }
}

const loadFeature = async () => {
  if (!props.isSuper) return
  featureReady.value = false
  try {
    const res = await axios.get('/admin/membership/settings')
    if (res.data?.code === 0) {
      featureEnabled.value = !!res.data.data?.enabled
    }
  } catch {
    featureEnabled.value = true
  } finally {
    featureReady.value = true
  }
}

const toggleFeature = async (value) => {
  if (!props.isSuper || !featureReady.value || featureSaving.value) return
  featureSaving.value = true
  try {
    const res = await axios.put('/admin/membership/settings', { enabled: value })
    if (res.data?.code !== 0) {
      featureReady.value = false
      featureEnabled.value = !value
      featureReady.value = true
      ElMessage.error(res.data?.message || '切换失败')
      return
    }
    ElMessage.success(value ? '会员功能已打开' : '会员功能已关闭')
  } catch {
    featureReady.value = false
    featureEnabled.value = !value
    featureReady.value = true
    ElMessage.error('切换失败')
  } finally {
    featureSaving.value = false
  }
}

const loadList = async () => {
  loading.value = true
  try {
    const params = {
      page: pagination.page,
      page_size: pagination.pageSize
    }
    if (searchForm.code) params.code = searchForm.code.trim()
    if (searchForm.plan_code) params.plan_code = searchForm.plan_code
    if (searchForm.channel) params.channel = searchForm.channel.trim()
    if (searchForm.status) params.status = searchForm.status
    if (searchForm.is_bound !== '') params.is_bound = searchForm.is_bound

    const res = await axios.get('/admin/membership/redeem-codes', { params })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '查询失败')
      return
    }
    list.value = res.data.data?.list || []
    pagination.total = Number(res.data.data?.total || 0)
  } catch {
    ElMessage.error('查询兑换码失败')
  } finally {
    loading.value = false
  }
}

const search = () => {
  pagination.page = 1
  loadList()
}

const resetSearch = () => {
  searchForm.code = ''
  searchForm.plan_code = ''
  searchForm.channel = ''
  searchForm.status = ''
  searchForm.is_bound = ''
  search()
}

const openGenerate = () => {
  generateForm.plan_code = plans.value[0]?.code || ''
  generateForm.count = 10
  generateForm.redeem_deadline = ''
  generateForm.channel = ''
  generateForm.remark = ''
  generateVisible.value = true
}

const submitGenerate = async () => {
  if (!generateForm.plan_code) {
    ElMessage.warning('请选择套餐')
    return
  }
  if (!generateForm.redeem_deadline) {
    ElMessage.warning('请设置兑换截止时间')
    return
  }
  generating.value = true
  try {
    const res = await axios.post('/admin/membership/redeem-codes', {
      plan_code: generateForm.plan_code,
      count: generateForm.count,
      redeem_deadline: generateForm.redeem_deadline,
      channel: generateForm.channel,
      remark: generateForm.remark
    })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '生成失败')
      return
    }
    const rows = res.data.data?.list || []
    generatedCodes.value = rows.map((r) => r.code)
    generateVisible.value = false
    resultVisible.value = true
    ElMessage.success(`已生成 ${rows.length} 个兑换码`)
    loadList()
  } catch {
    ElMessage.error('生成兑换码失败')
  } finally {
    generating.value = false
  }
}

const copyGenerated = async () => {
  try {
    await navigator.clipboard.writeText(generatedCodes.value.join('\n'))
    ElMessage.success('已复制')
  } catch {
    ElMessage.error('复制失败，请手动选择')
  }
}

const openRedeem = (row) => {
  redeemForm.code = row?.code || ''
  redeemForm.user_id = ''
  redeemVisible.value = true
}

const submitRedeem = async () => {
  const code = redeemForm.code.trim()
  const userIdRaw = String(redeemForm.user_id || '').trim()
  if (!code) {
    ElMessage.warning('请填写兑换码')
    return
  }
  const userId = Number(userIdRaw)
  if (!userIdRaw || !Number.isFinite(userId) || userId <= 0) {
    ElMessage.warning('请填写有效的用户ID')
    return
  }

  try {
    await ElMessageBox.confirm(`确认为用户ID ${userId} 兑换码 ${code}？`, '代兑确认', {
      type: 'warning'
    })
  } catch {
    return
  }

  redeeming.value = true
  try {
    const res = await axios.post('/admin/membership/redeem-codes/redeem', {
      code,
      user_id: userId
    })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '兑换失败')
      return
    }
    const data = res.data.data || {}
    ElMessage.success(
      `已兑换：用户ID ${data.user_id}，会员至 ${data.membership_end_time || '—'}`
    )
    redeemVisible.value = false
    loadList()
  } catch {
    ElMessage.error('兑换失败')
  } finally {
    redeeming.value = false
  }
}

const revokeByIds = async (ids) => {
  if (!ids.length) return
  await ElMessageBox.confirm(`确认作废选中的 ${ids.length} 个未使用兑换码？`, '作废确认', {
    type: 'warning'
  })
  const res = await axios.post('/admin/membership/redeem-codes/revoke', { ids })
  if (res.data?.code !== 0) {
    ElMessage.error(res.data?.message || '作废失败')
    return
  }
  ElMessage.success(`已作废 ${res.data.data?.revoked || 0} 个`)
  loadList()
}

const revokeSelected = async () => {
  try {
    await revokeByIds(selectedIds.value)
  } catch (e) {
    if (e !== 'cancel') ElMessage.error('作废失败')
  }
}

const revokeOne = async (row) => {
  try {
    await revokeByIds([row.id])
  } catch (e) {
    if (e !== 'cancel') ElMessage.error('作废失败')
  }
}

onMounted(async () => {
  await Promise.all([loadPlans(), loadFeature()])
  await loadList()
})
</script>

<style scoped>
.membership-management {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px;
  overflow: hidden;
}

.switch-card :deep(.el-card__body) {
  padding: 14px 16px;
}

.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.switch-title {
  font-size: 15px;
  font-weight: 600;
  color: #eaf0f8;
}

.switch-desc {
  margin-top: 4px;
  font-size: 12px;
  color: #8e9aaf;
  line-height: 1.5;
}

.search-card :deep(.el-card__body) {
  padding: 12px 12px 4px;
}

.list-card {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.list-card :deep(.el-card__body) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 12px;
}

.list-card-stretch {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.table-scroll {
  flex: 1;
  min-height: 0;
  width: 100%;
  overflow: hidden;
}

.pagination {
  padding-top: 10px;
  display: flex;
  justify-content: flex-end;
}

.muted {
  color: #8e9aaf;
}

.result-tip {
  margin: 0 0 8px;
  color: #8e9aaf;
  font-size: 13px;
}

.redeem-hint {
  margin: 0 0 0 96px;
  color: #8e9aaf;
  font-size: 12px;
  line-height: 1.5;
}
</style>
