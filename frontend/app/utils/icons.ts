import type { MediaType } from '~/generated/api'

// 媒体类型对应哪个图标（AppIcon 的名字）。界面图标的映射放前端，和文案同一待遇（D25）
export function iconForMediaType(type: MediaType): string {
  return type === 'audio' ? 'music' : 'film'
}
