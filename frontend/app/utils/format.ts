// 日期一律按 UTC 排。服务端渲染的结果按地址缓存、发给所有人（D13），按访客的时区排的话，
// 同一个地址不同人看到的就不一样，页面激活时也对不上
const dateFormatter = new Intl.DateTimeFormat('en', { dateStyle: 'medium', timeZone: 'UTC' })

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return ''
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? '' : dateFormatter.format(date)
}
