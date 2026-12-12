import type { Ref } from 'vue'
import type { Client } from '~/generated/api/client'

// 页面取数的统一入口：传一个 key 和一句调生成客户端的代码，拿到这份数据的 ref。
//
// - 服务端渲染时取一次，结果随页面发给浏览器，页面激活后不再取第二遍（Nuxt 的 payload 机制）。
// - key 要一份对应一个：同一份数据在两处用同一个 key，后一处直接用已有的结果。
// - 接口报错翻成页面的状态码（D46 的业务码 → HTTP 状态）：不存在的出 404，Go 出错或没应答出 502、503。
//   这些都不进页面缓存。
export async function useApi<T>(
  key: string,
  fetcher: (api: Client) => Promise<{ data: T }>,
): Promise<Ref<T>> {
  const { $api } = useNuxtApp()
  const { data, error } = await useAsyncData(key, async () => {
    try {
      return (await fetcher($api)).data
    } catch (err) {
      throw toPageError(err)
    }
  })
  // 取数失败要在 <script setup> 里抛出去，页面才出对应的状态码（Nuxt 的约定）。
  // 没抛出来说明取到了，所以这里的 data 一定有值
  if (error.value) throw error.value
  return data as Ref<T>
}
