export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },

  // 开发期把 /api 转给 Go 后端（D28），后端监听 :8080。
  // 用 Vite 开发服务器自带的代理。原先写的 Nitro devProxy 在这版 Nuxt（4.7.1）上没有了：
  // 写在顶上不报错也不生效，挪到 nitro 下面照样不生效。Nitro 的 routeRules 代理能用，但会进生产构建
  vite: {
    server: {
      proxy: {
        '/api': {
          target: 'http://127.0.0.1:8080',
          changeOrigin: true,
        },
      },
    },
  },

  routeRules: {
    // 玩具页（D38）：5 秒 swr，验缓存四件事，验完可删
    '/toy': { swr: 5 },
  },
})
