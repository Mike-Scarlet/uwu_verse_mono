import type { APIRequestContext, Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { INTERNAL_API_URL, SAMPLE } from './sample'

// 第 5 步的验收：点遍每个页面、翻页、?author= 范围、参数白名单。样例数据的 id 见 sample.ts。

const status = (page: Page) => page.locator('.pagination__status')
const units = (page: Page) => page.locator('.script-unit')
const cards = (page: Page) => page.locator('.card-grid .media-card')

/** 页面的内容在不跑脚本时就已经在 HTML 里（D12 选服务端渲染的理由），Go 的内部地址没漏进去（D28） */
async function expectServerRendered(request: APIRequestContext, path: string, needle: string) {
  const response = await request.get(path)
  expect(response.status(), path).toBe(200)
  const html = await response.text()
  expect(html, `${path} 的 HTML`).toContain(needle)
  expect(html, `${path} 不该带着 Go 的内部地址`).not.toContain(INTERNAL_API_URL)
}

test.describe('home', () => {
  test('lists the latest scripts, rendered on the server', async ({ page, request }) => {
    const response = await page.goto('/')
    expect(response?.status()).toBe(200)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest scripts')
    await expect(units(page)).toHaveCount(SAMPLE.pageSize)
    // 每条带着所属的媒体卡片（D51）
    await expect(page.locator('.script-unit .media-card')).toHaveCount(SAMPLE.pageSize)
    await expect(status(page)).toHaveText(`Page 1 of ${SAMPLE.homePages}`)
    await expect(page).toHaveTitle('uwuverse')
    await expectServerRendered(request, '/', 'Latest scripts')
  })

  test('does not hand the internal address to the browser', async ({ page }) => {
    await page.goto('/media/2')
    const payload = await page.evaluate(() => JSON.stringify(window.__NUXT__))
    expect(payload).not.toContain(INTERNAL_API_URL)
    expect(payload).not.toContain('apiInternalUrl')
  })

  test('pages through the list and back', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('link', { name: 'Next', exact: true }).click()
    await expect(page).toHaveURL('/?page=2')
    await expect(status(page)).toHaveText(`Page 2 of ${SAMPLE.homePages}`)
    // 第 1 页的规范地址不带参数
    await expect(page.getByRole('link', { name: 'Previous', exact: true })).toHaveAttribute('href', '/')
    await expect(page).toHaveTitle(`Latest scripts, page 2 · uwuverse`)

    await page.getByRole('link', { name: 'Next', exact: true }).click()
    await expect(page).toHaveURL('/?page=3')
    await expect(units(page)).toHaveCount(SAMPLE.homeLastPageItems)
    await expect(page.getByRole('link', { name: 'Next', exact: true })).toHaveCount(0)

    await page.getByRole('link', { name: 'Previous', exact: true }).click()
    await expect(page).toHaveURL('/?page=2')
    // 浏览器的后退回到来时的那一页
    await page.goBack()
    await expect(page).toHaveURL('/?page=3')
    await expect(units(page)).toHaveCount(SAMPLE.homeLastPageItems)
  })

  test('goes back to the top when the page number changes', async ({ page }) => {
    await page.goto('/')
    const next = page.getByRole('link', { name: 'Next', exact: true })
    await next.scrollIntoViewIfNeeded()
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(1000)
    await next.click()
    await expect(page).toHaveURL('/?page=2')
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
  })

  test('loads thumbnails from the image host', async ({ page }) => {
    await page.goto('/')
    const image = page.locator('.thumb__img').first()
    await expect.poll(() => image.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  })
})

// D16、D27：白名单之外的参数、值不合法的、第 1 页的 page，都 301 到规范地址
const redirects: Array<[from: string, to: string]> = [
  ['/?page=1', '/'],
  ['/?page=0', '/'],
  ['/?page=abc', '/'],
  ['/?page=01', '/'],
  ['/?foo=1', '/'],
  ['/?page=2&foo=1', '/?page=2'],
  ['/?page=2&page=3', '/?page=2'],
  ['/media/2?author=x', '/media/2'],
  ['/media/2?author=', '/media/2'],
  ['/media/2?page=3', '/media/2'],
  ['/script/4?author=1', '/script/4'],
  ['/media_creator/1?page=1&x=1', '/media_creator/1'],
  ['/script_creator/1?author=1', '/script_creator/1'],
]

test.describe('parameter whitelist', () => {
  for (const [from, to] of redirects) {
    test(`${from} redirects to ${to}`, async ({ request }) => {
      const response = await request.get(from, { maxRedirects: 0 })
      expect(response.status()).toBe(301)
      // Location 可能是相对地址，拿站点的地址当底来解析
      const location = new URL(response.headers().location, 'http://localhost')
      expect(location.pathname + location.search).toBe(to)
    })
  }

  test('canonical addresses are not redirected', async ({ request }) => {
    for (const path of ['/', '/?page=2', '/media/2?author=1', '/media_creator/1?page=2']) {
      const response = await request.get(path, { maxRedirects: 0 })
      expect(response.status(), path).toBe(200)
    }
  })
})

// 记录不存在、隐藏了（D30）、页码翻出范围（D52）、作者在这个媒体上没有脚本
const notFound = [
  '/?page=4',
  '/?page=999',
  '/media/999',
  '/media/8',
  '/media/abc',
  '/media/2?author=3',
  '/script/10',
  '/script/abc',
  '/media_creator/4',
  '/media_creator/abc',
  '/media_creator/1?page=3',
  '/script_creator/5',
  '/nope',
]

test.describe('not found', () => {
  for (const path of notFound) {
    test(`${path} is a 404 page`, async ({ page }) => {
      const response = await page.goto(path)
      expect(response?.status()).toBe(404)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText('Page not found')
    })
  }

  test('the error page leads back home', async ({ page }) => {
    await page.goto('/media/999')
    await page.getByRole('link', { name: 'Back to the home page' }).click()
    await expect(page).toHaveURL('/')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest scripts')
  })
})

test.describe('media page', () => {
  test('shows every author, with a link into each author’s scope', async ({ page, request }) => {
    await page.goto('/media/2')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Two Authors Work')
    await expect(units(page)).toHaveCount(2)
    await expect(page.getByRole('link', { name: 'Only scripts by Dave Scripts', exact: true })).toHaveAttribute(
      'href',
      '/media/2?author=1',
    )
    await expect(page.getByRole('link', { name: 'Only scripts by Erin', exact: true })).toHaveAttribute(
      'href',
      '/media/2?author=2',
    )
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', '/media/2')
    await expectServerRendered(request, '/media/2', 'Two Authors Work')
  })

  test('?author= shows only that author’s scripts', async ({ page, request }) => {
    const response = await page.goto('/media/2?author=2')
    expect(response?.status()).toBe(200)
    await expect(units(page)).toHaveCount(1)
    await expect(page.locator('.script-unit').getByRole('link', { name: 'Erin', exact: true })).toBeVisible()
    await expect(page.locator('.media-page__scope')).toContainText('Showing only scripts by Erin.')
    await expect(page.getByRole('link', { name: 'Show all scripts', exact: true })).toHaveAttribute('href', '/media/2')
    // 范围已经是单个作者了，每个单元旁边的缩小链接不出
    await expect(page.getByRole('link', { name: /Only scripts by/ })).toHaveCount(0)
    // 带 author 的那页 canonical 指回不带参数的（D15）
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', '/media/2')
    await expectServerRendered(request, '/media/2?author=2', 'Showing only scripts by Erin.')
  })

  test('narrows and widens by clicking', async ({ page }) => {
    await page.goto('/media/2')
    await page.getByRole('link', { name: 'Only scripts by Erin', exact: true }).click()
    await expect(page).toHaveURL('/media/2?author=2')
    await expect(units(page)).toHaveCount(1)
    await page.getByRole('link', { name: 'Show all scripts', exact: true }).click()
    await expect(page).toHaveURL('/media/2')
    await expect(units(page)).toHaveCount(2)
  })

  test('a media without a thumbnail shows the placeholder', async ({ page }) => {
    await page.goto('/media/6')
    await expect(page.locator('.media-block .thumb__placeholder')).toHaveText('No thumbnail')
    await expect(page.locator('.media-block .thumb img')).toHaveCount(0)
  })

  test('download links go through the affiliate address and are marked sponsored (D57)', async ({ page }) => {
    await page.goto('/media/1')
    const downloads = page.locator('.media-block__downloads a')
    await expect(downloads).toHaveCount(2)
    await expect(downloads.first()).toHaveAttribute('href', 'https://store-a.example/items/SSIS-001?via=uwuverse')
    for (const link of await downloads.all()) {
      expect(await link.getAttribute('rel')).toContain('sponsored')
      expect(await link.getAttribute('rel')).toContain('nofollow')
    }
  })

  test('a media without scripts says so', async ({ page }) => {
    await page.goto('/media/11')
    await expect(page.getByText('No scripts yet.')).toBeVisible()
  })

  test('leads to both owners', async ({ page }) => {
    await page.goto('/media/2')
    await expect(page.getByRole('link', { name: 'Alice Studio', exact: true })).toHaveAttribute(
      'href',
      '/media_creator/1',
    )
    await page.locator('.script-unit').getByRole('link', { name: 'Erin', exact: true }).click()
    await expect(page).toHaveURL('/script_creator/2')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Erin')
  })
})

test.describe('script page', () => {
  test('shows the posts and where to get the media', async ({ page, request }) => {
    await page.goto('/script/4')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Scripts for Two Platforms Work')
    // 同一个脚本发在两个平台，是两条（D39）
    const posts = page.locator('.script-unit__posts a')
    await expect(posts).toHaveCount(2)
    await expect(posts.first()).toHaveAttribute('rel', 'nofollow noopener')
    // 下载方式不在脚本单元块里，页面另外问了一次媒体（D51）。没有 Where to get it 小标题了
    //（站长 2026-12-14），按钮自己把话说全
    await expect(page.locator('.media-block__downloads .btn')).toContainText('Download on')
    await expect(page.locator('.media-block__downloads a')).toHaveCount(1)
    // 这页自己不带「去脚本单元页」的链接
    await expect(page.getByRole('link', { name: 'Script page', exact: true })).toHaveCount(0)
    await expectServerRendered(request, '/script/4', 'Two Platforms Work')
  })

  test('a unit whose script type is unknown says so (D56)', async ({ page }) => {
    await page.goto('/script/7')
    await expect(page.getByText('Unknown script type')).toBeVisible()
  })

  test('leads to both owners', async ({ page }) => {
    await page.goto('/script/4')
    await expect(page.locator('.script-unit').getByRole('link', { name: 'Dave Scripts', exact: true })).toHaveAttribute(
      'href',
      '/script_creator/1',
    )
    await page.locator('.media-block').getByRole('link', { name: 'Bob Circle', exact: true }).click()
    await expect(page).toHaveURL('/media_creator/2')
  })
})

test.describe('creator pages', () => {
  for (const [kind, name, lastPageItems] of [
    ['media_creator', 'Alice Studio', SAMPLE.aliceLastPageItems],
    ['script_creator', 'Dave Scripts', SAMPLE.daveLastPageItems],
  ] as const) {
    test(`${kind} page lists the media and pages`, async ({ page, request }) => {
      await page.goto(`/${kind}/1`)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
      await expect(cards(page)).toHaveCount(SAMPLE.pageSize)
      await expect(status(page)).toHaveText(`Page 1 of ${SAMPLE.creatorPages}`)
      await expect(page).toHaveTitle(`${name} · uwuverse`)
      await expectServerRendered(request, `/${kind}/1`, name)

      await page.getByRole('link', { name: 'Next', exact: true }).click()
      await expect(page).toHaveURL(`/${kind}/1?page=2`)
      await expect(cards(page)).toHaveCount(lastPageItems)
      await expect(page.getByRole('link', { name: 'Next', exact: true })).toHaveCount(0)
    })
  }

  test('a creator with nothing yet gets an empty page, not a 404 (D52)', async ({ page }) => {
    for (const [kind, text] of [
      ['media_creator', 'No media yet.'],
      ['script_creator', 'No scripts yet.'],
    ] as const) {
      const response = await page.goto(`/${kind}/6`)
      expect(response?.status()).toBe(200)
      await expect(page.getByText(text)).toBeVisible()
      await expect(page.locator('.pagination')).toHaveCount(0)
    }
  })

  test('a creator without homepage or platforms has no outside links', async ({ page }) => {
    await page.goto('/media_creator/5')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('No Account Studio')
    await expect(page.locator('.creator-links a')).toHaveCount(0)
  })

  test('lists the creator’s outside links', async ({ page }) => {
    await page.goto('/script_creator/1')
    const links = page.locator('.creator-links a')
    await expect(links).toHaveCount(3)
    for (const link of await links.all()) {
      expect(await link.getAttribute('rel')).toBe('nofollow noopener')
    }
  })

  test('leads from a card to the media page', async ({ page }) => {
    await page.goto('/media_creator/1')
    await cards(page).first().locator('.media-card__title a').click()
    await expect(page).toHaveURL(/\/media\/\d+$/)
    await expect(page.locator('.media-block__title')).toBeVisible()
  })
})

test.describe('clicking through', () => {
  test('home → media page', async ({ page }) => {
    await page.goto('/')
    const title = units(page).first().locator('.media-card__title a')
    const href = await title.getAttribute('href')
    expect(href).toMatch(/^\/media\/\d+$/)
    await title.click()
    await expect(page).toHaveURL(href!)
    await expect(page.locator('.media-block__title')).toBeVisible()
  })

  test('media → one author → script creator → media → media creator', async ({ page }) => {
    await page.goto('/media/2')
    await page.getByRole('link', { name: 'Only scripts by Erin', exact: true }).click()
    await expect(page).toHaveURL('/media/2?author=2')
    await expect(units(page)).toHaveCount(1)

    await page.locator('.script-unit').getByRole('link', { name: 'Erin', exact: true }).click()
    await expect(page).toHaveURL('/script_creator/2')
    await expect(cards(page).first()).toBeVisible()

    await cards(page).first().locator('.media-card__title a').click()
    await expect(page).toHaveURL(/\/media\/\d+$/)

    // 这部媒体是谁的由数据决定，不写死；要点是媒体块里的创作者名字链到媒体创作者页
    await page.locator('.media-block__by a').first().click()
    await expect(page).toHaveURL(/\/media_creator\/\d+$/)
  })

  test('home → script page → script creator', async ({ page }) => {
    await page.goto('/')
    // 悬停层不摆「去脚本页」了（入口收进媒体页）：先点卡片进媒体页，再走单元行里的链接
    await units(page).first().locator('.media-card__title a').click()
    await expect(page).toHaveURL(/\/media\/\d+$/)
    await page.getByRole('link', { name: 'Script page', exact: true }).first().click()
    await expect(page).toHaveURL(/\/script\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Scripts for ')
    // 第一条是谁写的由数据决定，从页面上读
    const creator = (await page.locator('.script-unit__creator').innerText()).trim()
    await page.locator('.script-unit').getByRole('link', { name: creator, exact: true }).click()
    await expect(page).toHaveURL(/\/script_creator\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(creator)
  })
})

test.describe('layout', () => {
  const pages = ['/', '/media/2', '/script/4', '/media_creator/1', '/media/999']
  for (const [device, viewport] of [
    ['desktop', { width: 1280, height: 900 }],
    ['phone', { width: 375, height: 812 }],
  ] as const) {
    test(`no horizontal overflow on a ${device}`, async ({ browser, baseURL }) => {
      const context = await browser.newContext({ baseURL, viewport })
      const page = await context.newPage()
      for (const path of pages) {
        await page.goto(path)
        await page.getByRole('heading', { level: 1 }).waitFor()
        const overflow = await page.evaluate(
          () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
        )
        expect(overflow, `${path} 在 ${viewport.width} 宽下横向溢出`).toBeLessThanOrEqual(0)
      }
      await context.close()
    })
  }
})
