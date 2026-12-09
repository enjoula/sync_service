<template>
  <div class="play-rate-management">
    <el-card class="search-card" shadow="hover">
      <el-form :inline="true" :model="searchForm" class="search-form" size="small" @submit.prevent>
        <el-form-item label="类型">
          <el-select v-model="searchForm.kind" clearable placeholder="全部" style="width: 140px">
            <el-option label="IP封禁" value="ban" />
            <el-option label="连续违规" value="violations" />
            <el-option label="IP窗口" value="ip" />
            <el-option label="账号窗口" value="user" />
          </el-select>
        </el-form-item>
        <el-form-item label="IP">
          <el-input
            v-model="searchForm.ip"
            clearable
            placeholder="支持模糊"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="用户ID">
          <el-input
            v-model="searchForm.user_id"
            clearable
            placeholder="精确匹配"
            style="width: 160px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" size="small" @click="search">搜索</el-button>
          <el-button size="small" @click="resetSearch">重置</el-button>
          <el-button size="small" :loading="loading" @click="loadList">刷新</el-button>
        </el-form-item>
      </el-form>
      <div class="hint">
        展示 video_service 播放封控 Redis 数据：IP 封禁 / 连续违规 / IP·账号滑动窗口。删除封禁默认同时清理关联 IP 窗口与违规计数，避免立刻再次触发。
      </div>
    </el-card>

    <el-card class="list-card" shadow="hover">
      <div class="list-card-stretch">
        <div class="table-scroll">
          <el-table :data="list" border height="100%" v-loading="loading" table-layout="fixed">
            <el-table-column prop="kind_label" label="类型" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="kindTagType(row.kind)" effect="plain">
                  {{ row.kind_label || row.kind }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="ip" label="IP" width="150" show-overflow-tooltip>
              <template #default="{ row }">{{ row.ip || '—' }}</template>
            </el-table-column>
            <el-table-column prop="user_id" label="用户ID" width="160" show-overflow-tooltip>
              <template #default="{ row }">{{ row.user_id || '—' }}</template>
            </el-table-column>
            <el-table-column prop="count" label="计数" width="80" align="center" />
            <el-table-column label="剩余TTL" width="110" align="center">
              <template #default="{ row }">{{ formatTTL(row.ttl_seconds) }}</template>
            </el-table-column>
            <el-table-column label="到期时间" width="170">
              <template #default="{ row }">{{ formatTime(row.expires_at) }}</template>
            </el-table-column>
            <el-table-column label="首/末请求" min-width="200" show-overflow-tooltip>
              <template #default="{ row }">
                <span v-if="row.first_seen_at || row.last_seen_at">
                  {{ formatTime(row.first_seen_at) }} ~ {{ formatTime(row.last_seen_at) }}
                </span>
                <span v-else>—</span>
              </template>
            </el-table-column>
            <el-table-column prop="key" label="Redis Key" min-width="220" show-overflow-tooltip />
            <el-table-column label="操作" width="150" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canWrite" link type="primary" size="small" @click="openEdit(row)">
                  编辑
                </el-button>
                <el-button v-if="canWrite" link type="danger" size="small" @click="remove(row)">
                  删除
                </el-button>
                <span v-if="!canWrite">—</span>
              </template>
            </el-table-column>
          </el-table>
        </div>
        <div class="pager">
          <el-pagination
            v-model:current-page="pagination.page"
            v-model:page-size="pagination.pageSize"
            :total="pagination.total"
            :page-sizes="[20, 50, 100]"
            layout="total, sizes, prev, pager, next"
            background
            small
            @size-change="loadList"
            @current-change="loadList"
          />
        </div>
      </div>
    </el-card>

    <el-dialog v-model="editVisible" :title="editTitle" width="460px" destroy-on-close>
      <el-form :model="editForm" label-width="96px" size="small">
        <el-form-item label="Key">
          <el-input :model-value="editForm.key" disabled />
        </el-form-item>
        <el-form-item label="类型">
          <el-input :model-value="editForm.kind_label" disabled />
        </el-form-item>
        <el-form-item v-if="editForm.kind === 'violations'" label="违规次数">
          <el-input-number v-model="editForm.count" :min="0" :max="1000" controls-position="right" />
        </el-form-item>
        <el-form-item :label="editForm.kind === 'ban' ? '封禁秒数' : 'TTL秒数'">
          <el-input-number
            v-model="editForm.ttl_seconds"
            :min="1"
            :max="7 * 24 * 3600"
            controls-position="right"
          />
        </el-form-item>
        <div v-if="editForm.kind === 'user' || editForm.kind === 'ip'" class="dialog-hint">
          窗口记录仅支持修改 TTL；如需清零次数请直接删除该记录。
        </div>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEdit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'

const props = defineProps({
  canWrite: { type: Boolean, default: false }
})

const loading = ref(false)
const saving = ref(false)
const list = ref([])
const searchForm = reactive({
  kind: '',
  ip: '',
  user_id: ''
})
const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0
})

const editVisible = ref(false)
const editForm = reactive({
  key: '',
  kind: '',
  kind_label: '',
  ttl_seconds: 3600,
  count: 0
})

const editTitle = computed(() => {
  if (editForm.kind === 'ban') return '编辑 IP 封禁'
  if (editForm.kind === 'violations') return '编辑连续违规'
  return '编辑封控记录'
})

const kindTagType = (kind) => {
  switch (kind) {
    case 'ban':
      return 'danger'
    case 'violations':
      return 'warning'
    case 'ip':
      return 'primary'
    case 'user':
      return 'info'
    default:
      return ''
  }
}

const formatTTL = (sec) => {
  if (sec == null) return '—'
  if (sec === -1) return '永久'
  if (sec < 0) return '—'
  if (sec < 60) return `${sec}s`
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return `${h}h ${m}m`
}

const formatTime = (value) => {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

const loadList = async () => {
  loading.value = true
  try {
    const res = await axios.get('/admin/play-rate/records', {
      params: {
        page: pagination.page,
        page_size: pagination.pageSize,
        kind: searchForm.kind || undefined,
        ip: searchForm.ip || undefined,
        user_id: searchForm.user_id || undefined
      }
    })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '加载失败')
      return
    }
    list.value = res.data.data?.list || []
    pagination.total = res.data.data?.total || 0
  } catch {
    ElMessage.error('加载封控记录失败')
  } finally {
    loading.value = false
  }
}

const search = () => {
  pagination.page = 1
  loadList()
}

const resetSearch = () => {
  searchForm.kind = ''
  searchForm.ip = ''
  searchForm.user_id = ''
  search()
}

const openEdit = (row) => {
  editForm.key = row.key
  editForm.kind = row.kind
  editForm.kind_label = row.kind_label || row.kind
  editForm.count = Number(row.count || 0)
  editForm.ttl_seconds = row.ttl_seconds > 0 ? Number(row.ttl_seconds) : row.kind === 'ban' ? 10800 : 600
  editVisible.value = true
}

const saveEdit = async () => {
  const payload = {}
  if (editForm.kind === 'violations') {
    payload.count = Number(editForm.count)
  }
  if (editForm.kind === 'ban' || editForm.kind === 'user' || editForm.kind === 'ip' || editForm.kind === 'violations') {
    payload.ttl_seconds = Number(editForm.ttl_seconds)
  }
  if (!payload.ttl_seconds && payload.ttl_seconds !== 0 && payload.count == null) {
    ElMessage.warning('请填写要修改的内容')
    return
  }

  saving.value = true
  try {
    const res = await axios.put('/admin/play-rate/record', payload, {
      params: { key: editForm.key }
    })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '保存失败')
      return
    }
    ElMessage.success('已保存')
    editVisible.value = false
    loadList()
  } catch {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

const remove = async (row) => {
  const isBan = row.kind === 'ban'
  const tip = isBan
    ? `确认删除封禁 ${row.ip || row.key}？将同时清理该 IP 窗口与相关连续违规记录。`
    : `确认删除记录 ${row.key}？`
  try {
    await ElMessageBox.confirm(tip, '删除确认', { type: 'warning' })
  } catch {
    return
  }

  try {
    const res = await axios.delete('/admin/play-rate/record', {
      params: { key: row.key },
      data: { reset_related: isBan }
    })
    if (res.data?.code !== 0) {
      ElMessage.error(res.data?.message || '删除失败')
      return
    }
    ElMessage.success(`已删除 ${res.data.data?.deleted || 1} 个 key`)
    loadList()
  } catch {
    ElMessage.error('删除失败')
  }
}

onMounted(loadList)
</script>

<style scoped>
.play-rate-management {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
}
.search-card {
  flex: 0 0 auto;
}
.hint {
  margin-top: 4px;
  color: #909399;
  font-size: 12px;
  line-height: 1.5;
}
.list-card {
  flex: 1;
  min-height: 0;
}
.list-card :deep(.el-card__body) {
  height: 100%;
  box-sizing: border-box;
}
.list-card-stretch {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.table-scroll {
  flex: 1;
  min-height: 0;
}
.pager {
  margin-top: 10px;
  display: flex;
  justify-content: flex-end;
}
.dialog-hint {
  color: #909399;
  font-size: 12px;
  line-height: 1.5;
  padding-left: 96px;
  margin-top: -6px;
}
.search-form {
  margin-bottom: 0;
}
</style>
