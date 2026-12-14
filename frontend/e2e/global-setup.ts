import type { FullConfig } from '@playwright/test'
import { SAMPLE } from './sample'

// 开跑前确认整套都在，缺了当场报出是哪一样，别让几十个用例各失败一遍
export default async function globalSetup(config: FullConfig) {
  const baseURL = config.projects[0]?.use.baseURL
  if (!baseURL) throw new Error('playwright.config.ts 里没有 baseURL')

  const units = await fetch(`${baseURL}/api/script_units?page=1`)
  if (!units.ok) {
    throw new Error(
      `前端到后端这一段不通：GET /api/script_units 回了 ${units.status}。` +
        '整套入口是 bash scripts/test-frontend.sh：它把图床和后端起在验收专用的端口上（后端默认 8081），跑完停掉',
    )
  }

  const body = (await units.json()) as { total_items?: number; items?: Array<{ media?: { thumbnail_url?: string | null } }> }
  if (body.total_items !== SAMPLE.scriptUnits) {
    throw new Error(
      `库里的脚本单元是 ${body.total_items} 条，样例数据应该是 ${SAMPLE.scriptUnits} 条。先跑 bash scripts/dev-db.sh`,
    )
  }

  const thumbnail = body.items?.find((unit) => unit.media?.thumbnail_url)?.media?.thumbnail_url
  const thumb = thumbnail ? await fetch(thumbnail) : null
  if (!thumb?.ok) {
    throw new Error(
      `缩略图取不到：${thumbnail ?? '样例里一个带缩略图的都没有'} 回了 ${thumb?.status ?? '没发请求'}。` +
        '图床起了吗？起了的话重跑 bash scripts/dev-db.sh 会把占位图传上去',
    )
  }
}
