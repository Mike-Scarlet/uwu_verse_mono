import type { RouterConfig } from '@nuxt/schema'

// 翻页、换范围都是同一条路径换参数。Nuxt 默认「路径没变就不动滚动条」，点下一页人会停在页尾。
// 这里改成：参数变了就当新页面，回到顶部。浏览器的前进后退照旧回到原来的位置
export default <RouterConfig>{
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.hash) return { el: to.hash, top: 0, left: 0 }
    const sameQuery = JSON.stringify(to.query) === JSON.stringify(from.query)
    if (to.path === from.path && sameQuery) return false
    return { left: 0, top: 0 }
  },
}
