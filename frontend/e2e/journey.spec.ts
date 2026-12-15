import { test, expect, settle } from './fixtures'

// 第 7 步完成标志的前一半：「Playwright 从首页点到每类页面」。一条用例走完一条访客路径，
// 全程点击不直跳地址：首页 → 脚本创作者 → 媒体 → 媒体创作者 → 搜索。别的用例各管各页，
// 这条管的是「链接都通、路走得通」——开发期（test-frontend.sh）和生产栈（test-acceptance.sh）都跑它
test.describe('journey', () => {
  test('walks from the home page to every kind of page by clicking', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Latest scripts')
    // 页眉搜索框的回车要应用接管后才走 JS 提交，后面每步都是接管后的 SPA 导航
    await settle(page)

    // 首页第一块的「by」行链到脚本创作者页
    await page.locator('.script-unit .script-unit__creator').first().click()
    await expect(page).toHaveURL(/\/script_creator\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

    // 创作者页的封面卡，标题链接抻开盖住整卡，点卡就是点它。
    // 从脚本创作者页进来带着 ?author= 范围（D15 的落地），所以路径后面可能有参数
    await page.locator('.card-grid .media-card .media-card__title a').first().click()
    await expect(page).toHaveURL(/\/media\/\d+(\?.*)?$/)

    // 媒体页「指回拥有者」：媒体块头部链到媒体创作者页
    await page.locator('.media-block__by .media-block__creator').click()
    await expect(page).toHaveURL(/\/media_creator\/\d+$/)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()

    // 页眉搜索框在最后一类页面上收尾：搜 SSIS001 能落到 SSIS-001（D59 的归一检索）
    await page.getByRole('searchbox', { name: 'Search by title, product code or creator name' }).fill('SSIS001')
    await page
      .getByRole('searchbox', { name: 'Search by title, product code or creator name' })
      .press('Enter')
    await expect(page).toHaveURL('/search?q=SSIS001')
    await expect(page.locator('#search-page-media .media-card__title a').first()).toContainText('SSIS-001')
  })
})
