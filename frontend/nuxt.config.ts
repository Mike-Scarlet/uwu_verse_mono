export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },

  // 开发期把 /api 转给 Go 后端（D28），后端监听 :8080
  devProxy: {
    '/api': {
      target: 'http://127.0.0.1:8080',
      changeOrigin: true,
    },
  },

  routeRules: {
    // 玩具页（D38）：5 秒 swr，验缓存四件事，验完可删
    '/toy': { swr: 5 },
  },
})
