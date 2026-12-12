// 页面和 server/middleware 共用的参数解析，所以放在 shared/：Nuxt 只在这里给两边都做自动导入。

// 页面认的参数都长一个样：不带前导零的正整数。不是这个形状的一律当没有（D16）
const ID_PATTERN = /^[1-9]\d*$/

// 路径里的 id、?author= 的值：合法就给出数字，不合法给 null
export function parseId(raw: unknown): number | null {
  if (typeof raw !== 'string' || !ID_PATTERN.test(raw)) return null
  const value = Number(raw)
  return Number.isSafeInteger(value) ? value : null
}

// ?page= 的值：没有它就是第 1 页（D52）
export function pageNumber(raw: unknown): number {
  return parseId(raw) ?? 1
}
