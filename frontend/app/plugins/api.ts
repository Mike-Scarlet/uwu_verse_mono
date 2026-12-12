import { createClient, createConfig } from '~/generated/api/client'
import { client } from '~/generated/api/client.gen'

// 页面取数都从这一个入口拿接口客户端（D2：只走从契约生成的类型化客户端，不自己写地址）。
//
// 浏览器里就是生成物自带的那个客户端：同源，带 /api 前缀，开发期经 Vite 代理、线上经反向代理到 Go（D28）。
// 服务端渲染那次不经代理：地址是相对的，到了服务器上等于「找 Nuxt 自己」，所以另建一个客户端，
// 直接找 Go 的内部地址。服务器上发的请求本来就不带访客的 cookie，所以烤进缓存的页面（D13）
// 里只可能有匿名的数据。
export default defineNuxtPlugin(() => {
  const api = import.meta.server
    ? createClient(createConfig({ baseUrl: useRuntimeConfig().apiInternalUrl }))
    : client
  return { provide: { api } }
})
