import { defineConfig } from '@playwright/test'

// 端到端测试（第 5 步的验收）。整套入口在仓库根目录：bash scripts/test-frontend.sh，
// 它把 lint、类型检查和这套测试一起跑。只跑测试是 cd frontend && npm run test:e2e。
//
// 要整套都在跑：装着样例数据的库、图床、后端、前端开发服务器。这套验收用自己的端口——
// 前端 E2E_WEB_PORT（默认 3001）、后端 E2E_API_PORT（默认 8081）——和平时在跑的那套
// （3000/8080，可能指着别的库）互不打扰，验收随时能跑，不用先停后起。开发服务器
// Playwright 自己起，端口上已有就复用；后端由 test-frontend.sh 按同一个 E2E_API_PORT 起；
// 图床两边共用 8090。缺了哪一样，e2e/global-setup.ts 开跑前先查，当场报出是哪一样。
// 浏览器用系统装的 Chrome，不下载（和爬虫同一个约定，AGENTS.md）
const webPort = Number(process.env.E2E_WEB_PORT) || 3001
const apiURL = `http://127.0.0.1:${Number(process.env.E2E_API_PORT) || 8081}`
const baseURL = process.env.PLAYWRIGHT_BASE_URL ?? `http://localhost:${webPort}`

// e2e/sample.ts 的泄露检查要知道 SSR 实际用的内部地址（worker 进程继承这里改过的环境）；
// 顺手让下面起开发服务器时也继承到，SSR 那半跟着 e2e 的后端走。没设才补，外面显式给了就尊重
process.env.NUXT_API_INTERNAL_URL ??= apiURL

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
        // 端口用命令行旗标传：环境变量喂 devServer.port 实测会丢（Windows，nuxt dev 在 worker
        // 里重读配置），旗标是权威的。URL 和构建目录还是走环境变量
        command: `npm run dev -- --port ${webPort}`,
        // /health 不碰后端，只等前端自己起来；首页要等后端，拿它当就绪的信号会把后端没起报成前端起不来
        url: `${baseURL}/health`,
        reuseExistingServer: true,
        // SSR 的内部地址由继承下去的 NUXT_API_INTERNAL_URL 管（上面补过），这里只补代理目标
        // 和构建目录（和平时那套分开，两个 nuxt dev 共用 .nuxt 会互相踩，见 nuxt.config.ts）
        env: {
          NUXT_DEV_API_URL: apiURL,
          NUXT_BUILD_DIR: '.nuxt-e2e',
        },
        timeout: 180_000,
        stdout: 'ignore',
        stderr: 'pipe',
      },
})
