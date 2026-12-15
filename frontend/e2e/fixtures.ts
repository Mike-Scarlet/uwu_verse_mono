import type { Page } from '@playwright/test'
import { expect, test as base } from '@playwright/test'

// 每个页面都成立的三件事收在这里，用例照常写，断言放在 afterEach：
// - 浏览器里脚本报错为零：水合对不上、接口没调通、图挂了都会在这里报出来
// - 没有水合警告
// - 页面上没有加载失败的资源。页面自己的地址 404 不算，那有的用例就是要它（比如 not found 那一组）
export const test = base.extend<{ errors: string[] }>({
  errors: [
    async ({ page }, use) => {
      const errors: string[] = []
      page.on('pageerror', (err) => errors.push(`pageerror: ${err.message}`))
      page.on('console', (message) => {
        const text = message.text()
        // 资源加载失败浏览器也会打一条 console.error，但不如下面按响应记的准，这里跳过
        if (message.type() === 'error' && !text.startsWith('Failed to load resource')) {
          errors.push(`console.error: ${text}`)
        }
        if (text.includes('Hydration')) errors.push(`hydration: ${text}`)
      })
      page.on('response', (response) => {
        if (response.status() >= 400 && response.request().resourceType() !== 'document') {
          errors.push(`http ${response.status()}: ${response.url()}`)
        }
      })
      await use(errors)
    },
    { auto: true },
  ],
})

/**
 * 等页面激活完再收尾。服务端渲染的 HTML 一到位，断言就能过，比激活早得多（实测 `load` 事件时应用还没开始挂载）。
 * 不等的话，激活时才报的错——水合对不上之类——用例已经结束了，这条断言就是空的。
 * 用例要测「接管之后」的行为时也可以自己先调一遍，比如页眉搜索框的回车：没接管时回车走的是浏览器原生提交
 */
export async function settle(page: Page) {
  // 这个用例没有用这个页面（只发了请求，或者自己另开了一个），没什么可等的
  if (page.url() === 'about:blank') return
  await page.waitForFunction(
    () => {
      const nuxt = (window as unknown as { useNuxtApp?: () => { isHydrating: boolean } }).useNuxtApp
      return typeof nuxt === 'function' && nuxt()?.isHydrating === false
    },
    undefined,
    { timeout: 15_000 },
  )
}

test.afterEach(async ({ page, errors }) => {
  // 用例本身已经失败了，就不再叠一条
  if (test.info().status !== test.info().expectedStatus) return
  await settle(page)
  expect(errors, '浏览器里的脚本报错').toEqual([])
})

export { expect }
