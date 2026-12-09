import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'

const STORAGE_PREFIX = 'admin_table_col_widths:'

function readStore(tableKey) {
  try {
    const raw = localStorage.getItem(`${STORAGE_PREFIX}${tableKey}`)
    if (!raw) return {}
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' ? parsed : {}
  } catch {
    return {}
  }
}

function writeStore(tableKey, widths) {
  try {
    localStorage.setItem(`${STORAGE_PREFIX}${tableKey}`, JSON.stringify(widths))
  } catch {
    // ignore quota / private mode errors
  }
}

function columnKey(column) {
  return column?.columnKey || column?.property || column?.label || ''
}

/**
 * 将 el-table 拖拽后的列宽持久化到 localStorage。
 * - 容器变宽：按用户设定宽度等比放大，填满可视区域
 * - 容器变窄：保持用户设定宽度为下限，表格可左右滚动
 *
 * @param {string} tableKey 页面内唯一表标识
 * @param {{ extraFixedWidth?: number | import('vue').Ref<number> | (() => number) }} [options]
 *        extraFixedWidth: 不走 colWidth 的固定列总宽（如 selection=44）
 */
export function useTableColumnWidths(tableKey, options = {}) {
  const saved = reactive(readStore(tableKey))
  /** 参与布局的列首选宽度（用户调整值或默认值） */
  const preferred = reactive({})
  const containerWidth = ref(0)
  const containerRef = ref(null)
  let observer = null

  const extraFixed = computed(() => {
    const raw = options.extraFixedWidth
    if (typeof raw === 'function') return Math.max(0, Number(raw()) || 0)
    if (raw && typeof raw === 'object' && 'value' in raw) return Math.max(0, Number(raw.value) || 0)
    return Math.max(0, Number(raw) || 0)
  })

  const preferredColSum = computed(() =>
    Object.values(preferred).reduce((sum, w) => sum + (Number(w) || 0), 0)
  )

  const scale = computed(() => {
    const sum = preferredColSum.value
    const available = containerWidth.value - extraFixed.value
    if (!sum || available <= 0) return 1
    return available > sum ? available / sum : 1
  })

  const displayWidths = computed(() => {
    const s = scale.value
    const out = {}
    for (const [key, w] of Object.entries(preferred)) {
      const n = Number(w)
      if (!Number.isFinite(n) || n <= 0) continue
      out[key] = Math.max(1, Math.round(n * s))
    }
    return out
  })

  // 表格根节点保持 100% 宽，由列宽总和决定是否出现内部横向滚动（兼容 fixed 列）
  const tableStyle = computed(() => ({ width: '100%' }))

  function ensurePreferred(key, fallback) {
    if (!key || preferred[key] != null) return
    if (saved[key] != null && Number.isFinite(Number(saved[key]))) {
      preferred[key] = Number(saved[key])
      return
    }
    if (fallback != null && Number.isFinite(Number(fallback))) {
      preferred[key] = Number(fallback)
    }
  }

  /** 有本地记录则用本地宽度，否则用默认值；返回当前展示宽度（可能已等比放大） */
  function colWidth(key, fallback) {
    ensurePreferred(key, fallback)
    const shown = displayWidths.value[key]
    if (shown != null) return shown
    if (fallback != null && Number.isFinite(Number(fallback))) return Number(fallback)
    return undefined
  }

  function onHeaderDragEnd(newWidth, _oldWidth, column) {
    const key = columnKey(column)
    if (!key || !Number.isFinite(newWidth)) return
    // 若当前处于放大态，把视觉宽度换算回用户基准宽度再存储
    const s = scale.value || 1
    const base = Math.max(1, Math.round(newWidth / s))
    preferred[key] = base
    saved[key] = base
    writeStore(tableKey, { ...saved })
  }

  function bindContainer(el) {
    if (observer) {
      observer.disconnect()
      observer = null
    }
    if (!el || typeof ResizeObserver === 'undefined') {
      containerWidth.value = 0
      return
    }
    const measure = () => {
      containerWidth.value = Math.max(0, Math.floor(el.clientWidth || 0))
    }
    measure()
    observer = new ResizeObserver(() => measure())
    observer.observe(el)
  }

  watch(
    containerRef,
    (el) => {
      bindContainer(el)
    },
    { flush: 'post' }
  )

  onBeforeUnmount(() => {
    if (observer) {
      observer.disconnect()
      observer = null
    }
  })

  return {
    colWidth,
    onHeaderDragEnd,
    containerRef,
    tableStyle,
    scale
  }
}
