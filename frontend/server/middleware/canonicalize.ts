// D16、D27：页面只认白名单里的参数，白名单之外的 301 到去掉后的规范地址。
// server/middleware 排在缓存之前，跳走的地址不占缓存。
//
// 白名单按页分，和 app/pages/ 下的路由对着：
//   /、/media_creator/{id}、/script_creator/{id}、/tag/{id}   翻页用 page
//   /media、/media/video、/media/audio                       翻页用 page（D62，最新媒体页）
//   /media/{id}                                             范围用 author（D15）
//   /search                                                 搜索词用 q（D20）
// 值不合法的、重复出现的，和白名单之外的一样去掉。一个参数合法的值长什么样由它自己的规则给，
// 规则同时给出规范写法，地址里留的是规范写法。
// 第 1 页的规范地址不带 page，两种写法只留一种，缓存里也只占一份。
// 搜索结果页不缓存（D17），照样过白名单：「只认白名单里的参数」是通用规则，一个词也只对应一个地址。

/** 不带前导零的正整数，没有第二种写法 */
const idParam = (value: string) => (parseId(value) === null ? null : value)

/** 同 idParam，但第 1 页的规范地址不带 page：page=1 等于没有这个参数 */
const pageParam = (value: string) => (value === '1' ? null : idParam(value))

/** 契约里 q 的上限，按字符数算 */
const QUERY_MAX_LENGTH = 100

/** 搜索词：去掉首尾空白后不空，不超过契约的上限。里面写什么不管——归一是 Go 的事（D36），
 *  地址里留访客的原样输入 */
const queryParam = (value: string) => {
  const trimmed = value.trim()
  return trimmed === '' || [...trimmed].length > QUERY_MAX_LENGTH ? null : trimmed
}

type ParamRule = (value: string) => string | null

type PageParams = { pattern: RegExp; params: ReadonlyMap<string, ParamRule> }

// 规则表用 Map 不用普通对象：对象上 ?constructor=x 这种参数名会查到原型上的东西
const PAGES: readonly PageParams[] = [
  { pattern: /^\/$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/media$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/media\/(?:video|audio)$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/media_creator\/[1-9]\d*$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/script_creator\/[1-9]\d*$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/media\/[1-9]\d*$/, params: new Map([['author', idParam]]) },
  { pattern: /^\/tag\/[1-9]\d*$/, params: new Map([['page', pageParam]]) },
  { pattern: /^\/search$/, params: new Map([['q', queryParam]]) },
]

export default defineEventHandler((event) => {
  if (!getRequestURL(event).search) return
  const url = getRequestURL(event)
  // 不是页面的地址（静态资源、以后别的路由）不管
  const page = PAGES.find((candidate) => candidate.pattern.test(url.pathname))
  if (!page) return

  const clean = new URLSearchParams()
  let extra = false
  for (const [key, value] of url.searchParams) {
    const rule = page.params.get(key)
    // 重复出现的只留第一个
    const canonical = rule && !clean.has(key) ? rule(value) : null
    if (canonical === null) {
      extra = true
    } else {
      // 规则改写了值（比如去掉首尾空白）：规范地址和访客进来的不一样，同样要跳
      if (canonical !== value) extra = true
      clean.append(key, canonical)
    }
  }
  if (!extra) return

  const query = clean.toString()
  return sendRedirect(event, `${url.pathname}${query ? `?${query}` : ''}`, 301)
})
