import type { NuxtError } from '#app'

// 接口的错误体（D46）：code 是「HTTP 状态码 × 100 + 两位序号」，message 恒为英文、只给开发看
interface ApiError {
  code: number
  message: string
}

function isApiError(err: unknown): err is ApiError {
  return typeof err === 'object' && err !== null && 'code' in err && typeof err.code === 'number'
}

// 把取数时的出错翻成页面给访客的状态码。不存在的（40401、40402）是 404；参数不合法（40001）也当 404，
// 页面认的参数进页面之前已经清过一遍，走到这里说明这条记录不可能存在；Go 自己出错（50001）是 502；
// 连不上 Go 是 503
export function toPageError(err: unknown): NuxtError<unknown> {
  if (isApiError(err)) {
    const status = Math.floor(err.code / 100)
    if (status === 404 || status === 400) return createError({ statusCode: 404, cause: err })
    return createError({ statusCode: 502, cause: err })
  }
  return createError({ statusCode: 503, cause: err })
}
