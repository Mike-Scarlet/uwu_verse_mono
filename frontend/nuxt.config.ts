// 前端的配置。
//
// nuxt.config.ts 在整站类型检查的 node 工程里（.nuxt/tsconfig.node.json 的 types 是空的），
// 环境变量的 process 要显式带上类型，@types/node 在 devDependencies 里钉着
import process from 'node:process'

// 接口怎么接到 Go（D28）分两半，开发期指向同一个地址，所以写成一个常量：
// - 浏览器那次：同源、带 /api 前缀。开发期由下面 Vite 的代理转给 Go，线上由反向代理转。
// - 服务端渲染那次：不经代理，直接找 Go 的内部地址（runtimeConfig.apiInternalUrl），见 app/plugins/api.ts。
// 开发期地址可用 NUXT_DEV_API_URL 换（默认 8080）：验收要在独立端口再起一套时，两半一起指过去。
// SSR 那半线上另有 NUXT_API_INTERNAL_URL 覆盖（Nuxt 自动映射 runtimeConfig），跟这个无关
const goDevUrl = process.env.NUXT_DEV_API_URL ?? 'http://127.0.0.1:8080'

// 公开页的缓存时长（D13）：服务端渲染的结果按地址缓存，过期后先发旧的、后台再渲染新的。
// 这个数只管内容多旧，不管缓存占多少：swr 的条目不带过期时间，条目数由地址数决定（D16、D27）
const pageCacheSeconds = 60

export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },

  // 构建产物目录可用 NUXT_BUILD_DIR 换，默认 .nuxt。e2e 起第二套开发服务器时必须换：
  // 两个 nuxt dev 实例共用 .nuxt 会互相踩——一边把另一边写出来的文件当变更热重载（实测把
  // 平时那套搞挂），自己还卡在 types 生成上起不来。第二实例的端口由 `nuxt dev --port` 旗标给，
  // 不走环境变量：devServer.port 读环境变量实测会丢（Windows，旗标是权威的）
  buildDir: process.env.NUXT_BUILD_DIR ?? '.nuxt',
  modules: [
    '@nuxt/eslint',
    // 开发期关掉页面缓存。开着的话，改完代码第一次整页刷新拿到的还是上一轮渲染的旧页面
    // （浏览器加载的却是新代码，两边对不上），刚改完就跑的端到端测试也会因此假失败。
    // 缓存规则只在生产构建里生效，到第 7 步整体验收
    (_options, nuxt) => {
      nuxt.hook('nitro:config', (nitroConfig) => {
        if (!nuxt.options.dev || !nitroConfig.routeRules) return
        for (const rule of Object.values(nitroConfig.routeRules)) {
          if (rule && typeof rule === 'object' && typeof rule.swr === 'number') rule.swr = false
        }
      })
    },
  ],

  // 开发期把 /api 转给后端（D28）。Nuxt 4.7.1 没有 devProxy 了：顶层的和 nitro.devProxy 都不生效，
  // 顶层那个启动时也不报错
  vite: {
    server: {
      proxy: {
        '/api': { target: goDevUrl, changeOrigin: true },
      },
      // 多套开发服务器并存时（验收那套的构建目录是 .nuxt-e2e、回灌试看那套是 .nuxt-crawler，
      // 见下面的 buildDir），各自都不能把对方写出来的产物当成自己的源码变更——
      // 实测会热重载风暴，一边挂掉一边起不来
      watch: { ignored: ['.nuxt/**', '.nuxt-e2e/**', '.nuxt-crawler/**'] },
    },
  },

  // Go 的内部地址，只有服务端渲染拼页面时用（D28）。不放进 public：public 下的会随页面发给浏览器，
  // 这个用不着发。线上换成部署环境里的地址，环境变量是 NUXT_API_INTERNAL_URL
  runtimeConfig: {
    apiInternalUrl: goDevUrl,
  },

  css: ['~/assets/css/main.css'],

  routeRules: {
    // 公开页服务端渲染加 swr 缓存（D13）。秒数要写：不带数字的 swr 没有过期时间。
    // 只在生产构建里生效，开发期在上面关掉了。
    // 搜索结果页不烤（D17）：搜索词是任意的，烤了缓存键没有上限；搜索引擎也不需要收录它。
    // 这条开发期照样生效，上面关掉的只是 swr
    '/': { swr: pageCacheSeconds },
    '/media': { swr: pageCacheSeconds },
    '/media/**': { swr: pageCacheSeconds },
    '/media_creator/**': { swr: pageCacheSeconds },
    '/script_creator/**': { swr: pageCacheSeconds },
    '/tag/**': { swr: pageCacheSeconds },
    '/search': { ssr: false },
  },
})
