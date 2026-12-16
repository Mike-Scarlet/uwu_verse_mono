// 样例数据里写死的数和 id，来源是 backend/db/seed/0001_sample_data.sql（头注释列了各边界情况在哪）。
// 样例改了，这里要跟着改；global-setup.ts 会先核对总数，对不上就提示重建样例
export const SAMPLE = {
  /** 接口只给没隐藏的（D30）：表里 118 条脚本单元，能看到的 116 条 */
  scriptUnits: 116,
  pageSize: 50,
  /** 首页 118 条、每页 50 条，共 3 页，最后一页 16 条 */
  homePages: 3,
  homeLastPageItems: 16,
  /** 两类创作者页：Alice（媒体创作者 1）63 个媒体，Dave（脚本创作者 1）65 个，都是 2 页 */
  creatorPages: 2,
  aliceLastPageItems: 13,
  daveLastPageItems: 15,
  /** 搜索（D20）：每组最多给这么多条，给满了页面上显示成「20+」 */
  searchLimit: 20,
  /** tag 页（D61）：tag 3 'Audio' 挂了 15 个媒体，tag 1 '4K' 挂了 16 个（批量的上界 112 也挂它），
   *  都一页装得下；tag 9 '3D' 没有媒体挂它 */
  tagAudioMedia: 15,
  tag4KMedia: 16,
  /** 最新媒体页（D62）：可见媒体 110 部（112 部里 media 8 隐藏、media 10 挂在隐藏创作者名下），
   *  video 94、audio 16——批量段每 7 个一个音频（14、21、…、112），手写段只有 media 7。
   *  全部 3 页（最后一页 10 条）、video 2 页（第 2 页 44 条）、audio 一页装得下 */
  mediaTotal: 110,
  mediaVideo: 94,
  mediaAudio: 16,
  mediaAllLastPageItems: 10,
  mediaVideoLastPageItems: 44,
} as const

// 服务端渲染找 Go 用的内部地址（nuxt.config.ts 的 runtimeConfig.apiInternalUrl）。它不该发给浏览器
export const INTERNAL_API_URL = process.env.NUXT_API_INTERNAL_URL ?? 'http://127.0.0.1:8080'
