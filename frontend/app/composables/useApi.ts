import type { Ref } from 'vue'
import type { Client } from '~/generated/api/client'

// 页面取数的统一入口：传一个 key 和一句调生成客户端的代码，拿到这份数据的 ref。
//
// - 服务端渲染时取一次，结果随页面发给浏览器，页面激活后不再取第二遍（Nuxt 的 payload 机制）。
// - key 要一份对应一个：同一份数据在两处用同一个 key，后一处直接用已有的结果。
// - 接口报错翻成页面的状态码（D46 的业务码 → HTTP 状态）：不存在的出 404，Go 出错或没应答出 502、503。
//   这些都不进页面缓存。
//
// 两种姿势（lazy 是搜索结果页 2026-12-16 加的）：
// - useApi，阻塞：setup 里 await，取数失败抛出去，页面按状态码出整页错误页（Nuxt 的约定）。
// - useApiLazy，不阻塞：setup 不挂起，页面先渲染出来，结果到没到由页面按 status 摆（比如骨架）。
//   用在取数只发生在浏览器的页面上：阻塞的写法正文整块空着等接口，换参数时新组件挂起，
//   上一份的旧内容还挂在屏上。失败不在 setup 抛——那时页面早就出来了，页面自己 watch error
//   调 showError，照样是那张整页错误页。
//   key 照旧要一份对应一个：同一个 key 上缓存住的结果（前进后退回到查过的词）status 直接是
//   success，不出骨架。

type LazyApi<T> = {
  data: Ref<T | null>
  status: Ref<'idle' | 'pending' | 'success' | 'error'>
  error: Ref<Error | null>
}

function runApi<T>(key: string, fetcher: (api: Client) => Promise<{ data: T }>, lazy: boolean) {
  const { $api } = useNuxtApp()
  return useAsyncData(
    key,
    async () => {
      try {
        return (await fetcher($api)).data
      } catch (err) {
        throw toPageError(err)
      }
    },
    { lazy },
  )
}

export async function useApi<T>(
  key: string,
  fetcher: (api: Client) => Promise<{ data: T }>,
): Promise<Ref<T>> {
  // 阻塞姿势必须 await：服务端要等结果才能拼页面
  const { data, error } = await runApi(key, fetcher, false)
  // 取数失败要在 <script setup> 里抛出去，页面才出对应的状态码（Nuxt 的约定）。
  // 没抛出来说明取到了，所以这里的 data 一定有值
  if (error.value) throw error.value
  return data as Ref<T>
}

export function useApiLazy<T>(
  key: string,
  fetcher: (api: Client) => Promise<{ data: T }>,
): LazyApi<T> {
  const { data, status, error } = runApi(key, fetcher, true)
  // Nuxt 把「还没有」表示成 undefined，这里归一成 null 交出去，调用方的类型只有一层
  return {
    data: computed(() => data.value ?? null),
    status,
    error: computed(() => error.value ?? null),
  }
}
