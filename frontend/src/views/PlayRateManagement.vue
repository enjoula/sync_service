<template>
  <div class="play-rate-management">
    <el-card class="search-card" shadow="hover">
      <el-form :inline="true" :model="searchForm" class="search-form" size="small" @submit.prevent>
        <el-form-item label="IP">
          <el-input
            v-model="searchForm.ip"
            clearable
            placeholder="支持模糊"
            style="width: 180px"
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
        仅展示当前仍生效的 IP 封禁（默认约 3 小时）。「触发账号」为触发封禁时的用户；旧封禁记录可能无账号信息。
      </div>
    </el-card>

    <el-card class="list-card" shadow="hover">
      <div class="list-card-stretch">
        <div class="table-scroll">
          <el-table
            :data="list"
            border
            allow-drag-last-column
            height="100%"
            v-loading="loading"
            table-layout="fixed"
            @header-dragend="onColDragEnd"
          >
            <el-table-column prop="ip" label="封禁 IP" :width="colWidth('ip', 150)" show-overflow-tooltip>
              <template #default="{ row }">{{ row.ip || '—' }}</template>
            </el-table-column>
            <el-table-column prop="user_id" label="用户ID" :width="colWidth('user_id', 160)" show-overflow-tooltip>
              <template #default="{ row }">{{ row.user_id || '—' }}</template>
            </el-table-column>
            <el-table-column prop="username" label="用户账号" :width="colWidth('username', 140)" show-overflow-tooltip>
              <template #default="{ row }">{{ row.username || '—' }}</template>
            </el-table-column>
            <el-table-column prop="nickname" label="昵称" :width="colWidth('nickname', 120)" show-overflow-tooltip>
              <template #default="{ row }">{{ row.nickname || '—' }}</template>
            </el-table-column>
            <el-table-column column-key="ttl" label="剩余时长" :width="colWidth('ttl', 120)" align="center">
              <template #default="{ row }">{{ formatTTL(row.ttl_seconds) }}</template>
            </el-table-column>
            <el-table-column column-key="expires_at" label="到期时间" :width="colWidth('expires_at', 170)">
              <template #default="{ row }">{{ formatTime(row.expires_at) }}</template>
            </el-table-column>
            <el-table-column prop="key" label="Redis Key" :width="colWidth('key')" min-width="220" show-overflow-tooltip />
            <el-table-column column-key="actions" label="操作" :width="colWidth('actions', 150)" fixed="right">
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

    <el-dialog v-model="editVisible" title="编辑 IP 封禁" width="460px" destroy-on-close>
      <el-form :model="editForm" label-width="96px" size="small">
        <el-form-item label="IP">
          <el-input :model-value="editForm.ip" disabled />
        </el-form-item>
        <el-form-item label="触发账号">
          <el-input :model-value="editForm.account" disabled />
        </el-form-item>
        <el-form-item label="Key">
          <el-input :model-value="editForm.key" disabled />
        </el-form-item>
        <el-form-item label="封禁秒数">
          <el-input-number
            v-model="editForm.ttl_seconds"
            :min="1"
            :max="7 * 24 * 3600"
            controls-position="right"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEdit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTableColumnWidths } from '../composables/useTableColumnWidths'

defineProps({
  canWrite: { type: Boolean, default: false }
})

const { colWidth, onHeaderDragEnd: onColDragEnd } = useTableColumnWidths('play-rate-ban-list')

const loading = ref(false)
const saving = ref(false)
const list = ref([])
const searchForm = reactive({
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
  ip: '',
  account: '',
  ttl_seconds: 10800
})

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

const accountText = (row) => {
  if (row.username) {
    return row.nickname ? `${row.username}（${row.nickname}）` : row.username
  }
  if (row.user_id) return `ID ${row.user_id}`
  return '—'
}

const loadList = async () => {
  loading.value = true
  try {
    const res = await axios.get('/admin/play-rate/records', {
      params: {
        page: pagination.page,
        page_size: pagination.pageSize,
        kind: 'ban',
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
    ElMessage.error('加载封禁记录失败')
  } finally {
    loading.value = false
  }
}

const search = () => {
  pagination.page = 1
  loadList()
}

const resetSearch = () => {
  searchForm.ip = ''
  searchForm.user_id = ''
  search()
}

const openEdit = (row) => {
  editForm.key = row.key
  editForm.ip = row.ip || ''
  editForm.account = accountText(row)
  editForm.ttl_seconds = row.ttl_seconds > 0 ? Number(row.ttl_seconds) : 10800
  editVisible.value = true
}

const saveEdit = async () => {
  saving.value = true
  try {
    const res = await axios.put(
      '/admin/play-rate/record',
      { ttl_seconds: Number(editForm.ttl_seconds) },
      { params: { key: editForm.key } }
    )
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
  try {
    await ElMessageBox.confirm(
      `确认删除封禁 ${row.ip || row.key}？将同时清理该 IP 窗口与相关连续违规记录。`,
      '删除确认',
      { type: 'warning' }
    )
  } catch {
    return
  }

  try {
    const res = await axios.delete('/admin/play-rate/record', {
      params: { key: row.key },
      data: { reset_related: true }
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
.search-form {
  margin-bottom: 0;
}
</style>
