import type { APIRequestContext, Page } from '@playwright/test'
import { expect, settle, test } from './fixtures'
import { INTERNAL_API_URL, SAMPLE } from './sample'

// 第 5 步的验收：点遍每个页面、翻页、?author= 范围、参数白名单。第 6 步加了搜索。样例数据的 id 见 sample.ts。

const status = (page: Page) => page.locator('.pagination__status')
const units = (page: Page) => page.locator('.script-unit')
const cards = (page: Page) => page.locator('.card-grid .media-card')
const searchBox = (page: Page) => page.getByRole('searchbox', { name: 'Search by title, product code or creator name' })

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
    // 生产的 payload 是 <script id="__NUXT_DATA__"> 的 JSON，window.__NUXT__ 只有开发服务器上有
    // （第 7 步整体验收对着生产栈跑时抓出来的：老写法在生产上是 undefined，检查整个落空）
    const payload = await page.evaluate(() => {
      const data = document.getElementById('__NUXT_DATA__')?.textContent
      const legacy = (window as unknown as { __NUXT__?: unknown }).__NUXT__
      if (data === undefined && legacy === undefined) return null
      return JSON.stringify([data, legacy])
    })
    if (payload === null) throw new Error('浏览器侧的 payload（__NUXT_DATA__ 或 window.__NUXT__）不存在，检查落空')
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

// D16、D27：白名单之外的参数、值不合法的、第 1 页的 page，都 301 到规范地址。
// 搜索结果页不缓存，照样过白名单（D20）：q 去掉首尾空白后不空才留，重复的留第一个，超长的去掉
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
  ['/media_creator/1?page=1&x=1', '/media_creator/1'],
  ['/script_creator/1?author=1', '/script_creator/1'],
  ['/tag/3?page=1', '/tag/3'],
  ['/tag/3?foo=1', '/tag/3'],
  ['/media?page=1', '/media'],
  ['/media?foo=1', '/media'],
  ['/media/video?page=1', '/media/video'],
  ['/media/video?foo=1', '/media/video'],
  ['/media/audio?page=1', '/media/audio'],
  ['/media/video?author=1', '/media/video'],
  ['/search?foo=1', '/search'],
  ['/search?q=', '/search'],
  ['/search?q=%20%20', '/search'],
  ['/search?page=2', '/search'],
  ['/search?q=alice&foo=1', '/search?q=alice'],
  ['/search?q=alice&q=bob', '/search?q=alice'],
  ['/search?q=%20alice%20', '/search?q=alice'],
  // 参数名撞上对象原型上的名字，也不能混过去
  ['/search?constructor=x', '/search'],
  [`/search?q=${'a'.repeat(101)}`, '/search'],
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
    for (const path of [
      '/',
      '/?page=2',
      '/media',
      '/media/video?page=2',
      '/media/2?author=1',
      '/media_creator/1?page=2',
      '/tag/3',
      '/search?q=alice',
    ]) {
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
  '/media/vide',
  '/media/2?author=3',
  '/media?page=4',
  '/media/video?page=3',
  '/media/audio?page=2',
  '/media_creator/4',
  '/media_creator/abc',
  '/media_creator/1?page=3',
  '/script_creator/5',
  '/tag/9999',
  '/tag/abc',
  '/tag/3?page=2',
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
  test('shows every author’s scripts', async ({ page, request }) => {
    await page.goto('/media/2')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Two Authors Work')
    await expect(units(page)).toHaveCount(2)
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
    // 带 author 的那页 canonical 指回不带参数的（D15）
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', '/media/2')
    await expectServerRendered(request, '/media/2?author=2', 'Showing only scripts by Erin.')
  })

  test('coming from a script creator’s page lands in their scope, and widens back (D15)', async ({ page }) => {
    // Erin（脚本创作者 2）页上的卡片点进媒体，落的是她自己的范围
    await page.goto('/script_creator/2')
    await page.getByRole('link', { name: 'Two Authors Work', exact: true }).click()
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

  // 原脚本单元页的断言并进媒体页：同一个脚本发在两个平台是两条（D39），下载方式是媒体块的（D51）
  test('a unit’s posts and the media’s downloads on one page (D39, D51)', async ({ page }) => {
    await page.goto('/media/3')
    const posts = page.locator('.script-unit__posts a')
    await expect(posts).toHaveCount(2)
    await expect(posts.first()).toHaveAttribute('rel', 'nofollow noopener')
    // 没有 Where to get it 小标题了（站长 2026-12-14），按钮自己把话说全
    await expect(page.locator('.media-block__downloads .btn')).toContainText('Download on')
    await expect(page.locator('.media-block__downloads a')).toHaveCount(1)
    // 通到两个主人：单元链脚本创作者，媒体块链媒体创作者
    await expect(page.locator('.script-unit').getByRole('link', { name: 'Dave Scripts', exact: true })).toHaveAttribute(
      'href',
      '/script_creator/1',
    )
    await page.locator('.media-block__by').getByRole('link', { name: 'Bob Circle', exact: true }).click()
    await expect(page).toHaveURL('/media_creator/2')
  })

  test('a unit whose script type is unknown says so (D56)', async ({ page }) => {
    await page.goto('/media/6')
    await expect(page.getByText('Unknown script type')).toBeVisible()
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

test.describe('tag page', () => {
  // tag 3 'Audio'：手写的 media 7，加批量里 14 个，共 15 条，一页装得下
  test('lists the media tagged, server-rendered (D61)', async ({ page, request }) => {
    await page.goto('/tag/3')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Audio')
    await expect(page.locator('.tag-page__count')).toHaveText(`${SAMPLE.tagAudioMedia} media`)
    await expect(cards(page)).toHaveCount(SAMPLE.tagAudioMedia)
    await expect(page.locator('.pagination')).toHaveCount(0)
    await expect(page).toHaveTitle('Audio · uwuverse')
    await expectServerRendered(request, '/tag/3', 'Audio')
    // 社团名不是自指信息，卡上留着（媒体创作者页才关）
    await expect(cards(page).first().locator('.media-card__meta')).toBeVisible()
  })

  test('an empty tag gets an empty page, not a 404 (D52)', async ({ page }) => {
    // tag 9 '3D'：样例里没挂任何媒体
    const response = await page.goto('/tag/9')
    expect(response?.status()).toBe(200)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('3D')
    await expect(page.getByText('No media yet.')).toBeVisible()
    await expect(page.locator('.pagination')).toHaveCount(0)
  })

  test('the media page’s tag pills lead to the tag page', async ({ page }) => {
    // media 1 挂了 4K 和 English Subtitles，药丸按 tag id 升序，点第一个
    await page.goto('/media/1')
    await page.locator('.tag-list').getByRole('link', { name: '4K' }).click()
    await expect(page).toHaveURL('/tag/1')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('4K')
    await expect(cards(page)).toHaveCount(SAMPLE.tag4KMedia)
  })
})

test.describe('media feed page', () => {
  // 可见媒体 110 部：批量撑起的翻页（3 页），手写的边界媒体混在队列里（seed 头注释）
  test('lists all visible media, server-rendered (D62)', async ({ page, request }) => {
    const response = await page.goto('/media')
    expect(response?.status()).toBe(200)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest media')
    await expect(page.locator('.page-head__count')).toHaveText(`${SAMPLE.mediaTotal} media`)
    await expect(cards(page)).toHaveCount(SAMPLE.pageSize)
    await expect(status(page)).toHaveText(`Page 1 of 3`)
    await expect(page).toHaveTitle('Latest media · uwuverse')
    await expectServerRendered(request, '/media', 'Latest media')
    // 当前档亮着当位置记号
    await expect(page.locator('.feed-tabs__tab--active')).toHaveText('All')
  })

  test('tabs switch the type and the cards follow', async ({ page, request }) => {
    await page.goto('/media')
    await page.locator('.feed-tabs').getByRole('link', { name: 'Video' }).click()
    await expect(page).toHaveURL('/media/video')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest videos')
    await expect(page.locator('.page-head__count')).toHaveText(`${SAMPLE.mediaVideo} media`)
    await expect(cards(page)).toHaveCount(SAMPLE.pageSize)
    await expect(status(page)).toHaveText('Page 1 of 2')
    await expect(page.locator('.feed-tabs__tab--active')).toHaveText('Video')

    await page.locator('.feed-tabs').getByRole('link', { name: 'Audio' }).click()
    await expect(page).toHaveURL('/media/audio')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest audio')
    await expect(cards(page)).toHaveCount(SAMPLE.mediaAudio)
    await expect(page.locator('.pagination')).toHaveCount(0)
    await expect(page.locator('.feed-tabs__tab--active')).toHaveText('Audio')
    await expectServerRendered(request, '/media/audio', 'Latest audio')
  })

  test('pages to the end and the oldest media is at the bottom', async ({ page }) => {
    await page.goto('/media/video')
    await page.getByRole('link', { name: 'Next', exact: true }).click()
    await expect(page).toHaveURL('/media/video?page=2')
    await expect(cards(page)).toHaveCount(SAMPLE.mediaVideoLastPageItems)
    await expect(page.getByRole('link', { name: 'Next', exact: true })).toHaveCount(0)

    await page.goto('/media?page=3')
    await expect(cards(page)).toHaveCount(SAMPLE.mediaAllLastPageItems)
    // 垫底的是最早收录的 media 1
    await expect(cards(page).last()).toContainText('SSIS-001 Sample Title')
  })

  test('the header nav leads to the feed', async ({ page }) => {
    await page.goto('/')
    await page.locator('.site-header__nav').getByRole('link', { name: 'Media' }).click()
    await expect(page).toHaveURL('/media')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest media')
    await expect(cards(page)).toHaveCount(SAMPLE.pageSize)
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

  test('script creator → media (scoped) → script creator → media → media creator', async ({ page }) => {
    // 从 Erin（脚本创作者 2）页点进媒体落她自己的范围（D15 的入口，药丸退役了）；
    // 媒体块里她的名字再回创作者页；创作者页的卡片同样带着范围进来；
    // 最后媒体块里的社团名字链到媒体创作者页
    await page.goto('/script_creator/2')
    await page.getByRole('link', { name: 'Two Authors Work', exact: true }).click()
    await expect(page).toHaveURL('/media/2?author=2')
    await expect(units(page)).toHaveCount(1)

    await page.locator('.script-unit').getByRole('link', { name: 'Erin', exact: true }).click()
    await expect(page).toHaveURL('/script_creator/2')
    await expect(cards(page).first()).toBeVisible()

    await cards(page).first().locator('.media-card__title a').click()
    await expect(page).toHaveURL(/\/media\/\d+\?author=2$/)

    // 这部媒体是谁的由数据决定，不写死；要点是媒体块里的创作者名字链到媒体创作者页
    await page.locator('.media-block__by a').first().click()
    await expect(page).toHaveURL(/\/media_creator\/\d+$/)
  })

  test('home → media → script creator', async ({ page }) => {
    // 首页的卡片点进媒体页，单元行里脚本作者的名字再通到脚本创作者页
    await page.goto('/')
    await units(page).first().locator('.media-card__title a').click()
    await expect(page).toHaveURL(/\/media\/\d+$/)
    // 第一条是谁写的由数据决定，从页面上读
    const creator = (await page.locator('.script-unit__creator').innerText()).trim()
    await page.locator('.script-unit').getByRole('link', { name: creator, exact: true }).click()
    await expect(page).toHaveURL(/\/script_creator\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(creator)
  })
})

// 搜索（D20）。搜索框在页眉里，所有页面同一个位置；结果页不烤（D17），正文是浏览器里渲染的
test.describe('search', () => {
  /** 一组结果的标题链接：媒体是卡片上的标题，创作者是紧凑卡上的名字（链接是整行的 <a>） */
  const mediaTitles = (page: Page) => page.locator('#search-page-media .media-card__title a')
  const creatorNames = (page: Page, group: 'media-creators' | 'script-creators') =>
    page.locator(`#search-page-${group} .creator-row__text`)
  const creatorLinks = (page: Page, group: 'media-creators' | 'script-creators') =>
    page.locator(`#search-page-${group} .creator-row__link`)

  test('searches from the header on any page and lands on the results page', async ({ page }) => {
    await page.goto('/media/2')
    await searchBox(page).fill('SSIS001')
    await searchBox(page).press('Enter')
    await expect(page).toHaveURL('/search?q=SSIS001')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Results for “SSIS001”')
    await expect(mediaTitles(page)).toHaveCount(1)
    await expect(mediaTitles(page).first()).toHaveText('SSIS-001 Sample Title')
    // 只有媒体命中：空的两组不显示
    await expect(page.locator('#search-page-media-creators, #search-page-script-creators')).toHaveCount(0)
    // 页眉的输入框带着当前词
    await expect(searchBox(page)).toHaveValue('SSIS001')
    // 结果页不给搜索引擎收录（D17）
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex')
    // 结果通到它自己的页面
    await mediaTitles(page).first().click()
    await expect(page).toHaveURL('/media/1')
    await expect(page.locator('.media-block__title')).toHaveText('SSIS-001 Sample Title')
  })

  // 第 6 步的完成标志：番号的几种写法搜到一样的结果（D36、D39）
  test('SSIS001 and ssis-001 give the same results (D36)', async ({ page }) => {
    const titlesFor = async (q: string) => {
      await page.goto(`/search?q=${encodeURIComponent(q)}`)
      await expect(mediaTitles(page).first()).toBeVisible()
      return mediaTitles(page).allTextContents()
    }
    const upper = await titlesFor('SSIS001')
    expect(upper).toEqual(['SSIS-001 Sample Title'])
    expect(await titlesFor('ssis-001')).toEqual(upper)
    // 全角写法、带空格的写法，归一后也一样
    expect(await titlesFor('ＳＳＩＳ－００１')).toEqual(upper)
    expect(await titlesFor('ssis 001')).toEqual(upper)
  })

  test('finds a media through its alias', async ({ page }) => {
    // 媒体 12 的标题是日文，英文名是别名 Nihongo Title Work
    await page.goto('/search?q=Nihongo')
    await expect(mediaTitles(page)).toHaveCount(1)
    await expect(mediaTitles(page).first()).toHaveAttribute('href', '/media/12')
  })

  test('finds creators through their aliases', async ({ page }) => {
    // DaveScripts 是 Dave Scripts 的别名；アリススタジオ 是 Alice Studio 的日文别名
    await page.goto('/search?q=DaveScripts')
    await expect(creatorNames(page, 'script-creators')).toHaveCount(1)
    await expect(creatorNames(page, 'script-creators').first()).toHaveText('Dave Scripts')
    await expect(creatorLinks(page, 'script-creators').first()).toHaveAttribute('href', '/script_creator/1')

    await page.goto(`/search?q=${encodeURIComponent('アリススタジオ')}`)
    await expect(creatorNames(page, 'media-creators')).toHaveCount(1)
    await expect(creatorNames(page, 'media-creators').first()).toHaveText('Alice Studio')
    await expect(creatorLinks(page, 'media-creators').first()).toHaveAttribute('href', '/media_creator/1')
    // 别的词也能搜到媒体创作者：三家里的头一家
    await page.goto('/search?q=studio')
    await expect(creatorNames(page, 'media-creators')).toHaveText(['Alice Studio', 'Empty Studio', 'No Account Studio'])
  })

  test('ranks the closest first and caps each group (D35)', async ({ page }) => {
    // work 命中 106 部，只给前 20 部：标题越短的相似度越高，相同的 id 小的在前；
    // 媒体 12 的标题是日文，靠别名 Nihongo Title Work 命中，排第 6
    await page.goto('/search?q=work')
    await expect(mediaTitles(page)).toHaveCount(SAMPLE.searchLimit)
    await expect(mediaTitles(page).nth(0)).toHaveText('Work With Hidden Unit')
    await expect(mediaTitles(page).nth(1)).toHaveText('Work Without Scripts')
    await expect(mediaTitles(page).nth(5)).toHaveText('日本語タイトルの作品')
    // 给满了就是还有没列出来的，计数带着加号
    await expect(page.locator('#search-page-media .search-page__count')).toHaveText(`${SAMPLE.searchLimit}+`)
  })

  test('never shows hidden records (D30)', async ({ page }) => {
    // Hidden Work、Work By Hidden Creator、Dan Circle、Hidden Scripter 都是隐藏的。
    // Work With Hidden Unit 自己可见，隐藏的是它下面的一个单元，卡片照出
    await page.goto('/search?q=hidden')
    await expect(mediaTitles(page)).toHaveCount(1)
    await expect(mediaTitles(page).first()).toHaveText('Work With Hidden Unit')
    await expect(page.locator('main')).not.toContainText('Hidden Work')
    await expect(page.locator('main')).not.toContainText('Hidden Creator')
    await expect(page.locator('main')).not.toContainText('Dan Circle')
    await expect(page.locator('main')).not.toContainText('Hidden Scripter')
  })

  test('says so when nothing matches', async ({ page }) => {
    await page.goto('/search?q=zzzz-nothing')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Results for “zzzz-nothing”')
    await expect(page.getByText('No results.')).toBeVisible()
    await expect(page.locator('main .media-card, main .creator')).toHaveCount(0)
  })

  test('shows a skeleton while the results load, then the results', async ({ page }) => {
    // 取数不阻塞页面（2026-12-16）：拖住搜索接口，中间态才看得见——结果不回来页面停在骨架上，
    // 放行后换成结果。正则里 ? 要转义，glob 的 ? 是单字符通配
    let openGate: () => void = () => {}
    const gate = new Promise<void>((resolve) => {
      openGate = resolve
    })
    await page.route(/\/api\/search\?/, async (route) => {
      await gate
      await route.continue()
    })
    await page.goto('/search?q=work')
    await expect(page.locator('.search-page__skeleton')).toBeVisible()
    openGate()
    await expect(mediaTitles(page).first()).toBeVisible()
    await expect(page.locator('.search-page__skeleton')).toHaveCount(0)
  })

  test('/search without a query only offers the search box', async ({ page }) => {
    await page.goto('/search')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Search')
    await expect(page.getByText('Try a media title')).toBeVisible()
    await expect(searchBox(page)).toHaveValue('')
    await searchBox(page).fill('alice')
    await searchBox(page).press('Enter')
    await expect(page).toHaveURL('/search?q=alice')
    await expect(creatorNames(page, 'media-creators').first()).toHaveText('Alice Studio')
  })

  test('searches again from the results page, and clears the box on the way out', async ({ page }) => {
    await page.goto('/search?q=alice')
    await expect(searchBox(page)).toHaveValue('alice')
    await searchBox(page).fill('erin')
    await searchBox(page).press('Enter')
    await expect(page).toHaveURL('/search?q=erin')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Results for “erin”')
    await expect(creatorNames(page, 'script-creators').first()).toHaveText('Erin')
    await creatorNames(page, 'script-creators').first().click()
    await expect(page).toHaveURL('/script_creator/2')
    await expect(searchBox(page)).toHaveValue('')
  })

  test('does not search on an empty box', async ({ page }) => {
    // 等页面接管完再按：没接管时回车走的是浏览器原生提交（页眉那个表单的 action），测不到这里的行为
    await page.goto('/media/2')
    await settle(page)
    await searchBox(page).press('Enter')
    await expect(page.locator('.media-block__title')).toHaveText('Two Authors Work')
    await expect(page).toHaveURL('/media/2')
  })

  // D17：结果页不烤，正文不在服务端的 HTML 里，是浏览器里渲染的
  test('is not rendered on the server (D17)', async ({ request }) => {
    const response = await request.get('/search?q=SSIS001')
    expect(response.status()).toBe(200)
    const html = await response.text()
    expect(html).not.toContain('SSIS-001 Sample Title')
    expect(html).not.toContain('Results for')
  })
})

test.describe('layout', () => {
  const pages = ['/', '/media', '/media/video', '/media/2', '/media/3', '/media_creator/1', '/media/999', '/search?q=work']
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
