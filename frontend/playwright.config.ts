import { defineConfig } from '@playwright/test'

// 端到端测试（第 5 步的验收）。整套入口在仓库根目录：bash scripts/test-frontend.sh，
// 它把 lint、类型检查和这套测试一起跑。只跑测试是 cd frontend && npm run test:e2e。
//
// 要整套都在跑：装着样例数据的库、图床、后端、前端开发服务器。开发服务器 Playwright 自己起，
// 已经在跑就复用；另外三样在 e2e/global-setup.ts 里开跑前先查，缺了当场报出是哪一样。
// 浏览器用系统装的 Chrome，不下载（和爬虫同一个约定，AGENTS.md）
const baseURL = process.env.PLAYWRIGHT_BASE_URL ?? 'http://localhost:3000'

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/global-setup.ts',
  fullyParallel: true,
  // 固定两个：开发服务器是按需编译的，一次涌进太多页面会把各个用例拖到超时
  workers: 2,
  reporter: 'list',
  use: {
    baseURL,
    channel: 'chrome',
    locale: 'en-US',
    viewport: { width: 1280, height: 900 },
    trace: 'retain-on-failure',
  },
  webServer: process.env.PLAYWRIGHT_BASE_URL
    ? undefined
    : {
        command: 'npm run dev',
        // /health 不碰后端，只等前端自己起来；首页要等后端，拿它当就绪的信号会把后端没起报成前端起不来
        url: `${baseURL}/health`,
        reuseExistingServer: true,
        timeout: 180_000,
        stdout: 'ignore',
        stderr: 'pipe',
      },
})
