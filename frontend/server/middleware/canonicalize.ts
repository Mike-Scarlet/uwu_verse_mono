// D16、D27：页面只认白名单里的参数，白名单之外的 301 到去掉后的规范地址。
// server/middleware 排在缓存之前，跳走的地址不占缓存。
//
// 白名单按页分，和 app/pages/ 下的路由对着：
//   /、/media_creator/{id}、/script_creator/{id}   翻页用 page
//   /media/{id}                                  范围用 author（D15）
//   /script/{id}                                 不认参数
// 值不合法的（不是不带前导零的正整数）、重复出现的，和白名单之外的一样去掉。
// 第 1 页的规范地址不带 page，两种写法只留一种，缓存里也只占一份。

type PageParams = { pattern: RegExp; params: readonly string[] }

const PAGES: readonly PageParams[] = [
  { pattern: /^\/$/, params: ['page'] },
  { pattern: /^\/media_creator\/[1-9]\d*$/, params: ['page'] },
  { pattern: /^\/script_creator\/[1-9]\d*$/, params: ['page'] },
  { pattern: /^\/media\/[1-9]\d*$/, params: ['author'] },
  { pattern: /^\/script\/[1-9]\d*$/, params: [] },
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
    const isPageOne = key === 'page' && value === '1'
    if (page.params.includes(key) && !clean.has(key) && parseId(value) !== null && !isPageOne) {
      clean.append(key, value)
    } else {
      extra = true
    }
  }
  if (!extra) return

  const query = clean.toString()
  return sendRedirect(event, `${url.pathname}${query ? `?${query}` : ''}`, 301)
})
