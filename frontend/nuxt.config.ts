// 前端的配置。
//
// 接口怎么接到 Go（D28）分两半，开发期指向同一个地址，所以写成一个常量：
// - 浏览器那次：同源、带 /api 前缀。开发期由下面 Vite 的代理转给 Go，线上由反向代理转。
// - 服务端渲染那次：不经代理，直接找 Go 的内部地址（runtimeConfig.apiInternalUrl），见 app/plugins/api.ts。
const goDevUrl = 'http://127.0.0.1:8080'

// 公开页的缓存时长（D13）：服务端渲染的结果按地址缓存，过期后先发旧的、后台再渲染新的。
// 这个数只管内容多旧，不管缓存占多少：swr 的条目不带过期时间，条目数由地址数决定（D16、D27）
const pageCacheSeconds = 60

export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },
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
    },
  },

  // Go 的内部地址，只有服务端渲染拼页面时用（D28）。不放进 public：public 下的会随页面发给浏览器，
  // 这个用不着发。线上换成部署环境里的地址，环境变量是 NUXT_API_INTERNAL_URL
  runtimeConfig: {
    apiInternalUrl: goDevUrl,
  },

  css: ['~/assets/css/main.css', '~/assets/css/themes.css'],

  routeRules: {
    // 公开页服务端渲染加 swr 缓存（D13）。秒数要写：不带数字的 swr 没有过期时间。
    // 只在生产构建里生效，开发期在上面关掉了。搜索结果页到第 6 步加 ssr: false（D17）
    '/': { swr: pageCacheSeconds },
    '/media/**': { swr: pageCacheSeconds },
    '/media_creator/**': { swr: pageCacheSeconds },
    '/script/**': { swr: pageCacheSeconds },
    '/script_creator/**': { swr: pageCacheSeconds },
  },
})
