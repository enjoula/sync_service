import { reactive } from 'vue'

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
 * 将 el-table 拖拽后的列宽持久化到 localStorage，刷新后恢复。
 * @param {string} tableKey 页面内唯一表标识
 */
export function useTableColumnWidths(tableKey) {
  const widths = reactive(readStore(tableKey))

  /** 有本地记录则用本地宽度，否则用默认值（可省略，留给 min-width） */
  function colWidth(key, fallback) {
    const saved = widths[key]
    if (saved != null && Number.isFinite(Number(saved))) {
      return Number(saved)
    }
    return fallback
  }

  function onHeaderDragEnd(newWidth, _oldWidth, column) {
    const key = columnKey(column)
    if (!key || !Number.isFinite(newWidth)) return
    widths[key] = Math.round(newWidth)
    writeStore(tableKey, { ...widths })
  }

  return { colWidth, onHeaderDragEnd }
}
