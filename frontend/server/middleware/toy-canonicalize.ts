// D27 的玩具版：/toy 只认 page 参数，白名单之外的参数 301 到去掉后的地址。
// 验证目的（D38）：非规范地址不占缓存。验完可删。
const ALLOWED = new Set(['page'])

export default defineEventHandler((event) => {
  const url = getRequestURL(event)
  if (url.pathname !== '/toy') return

  const extra = [...url.searchParams.keys()].filter((k) => !ALLOWED.has(k))
  if (extra.length === 0) return

  const clean = new URLSearchParams()
  for (const k of ALLOWED) {
    const v = url.searchParams.get(k)
    if (v !== null) clean.set(k, v)
  }
  const qs = clean.toString()
  return sendRedirect(event, `/toy${qs ? `?${qs}` : ''}`, 301)
})
