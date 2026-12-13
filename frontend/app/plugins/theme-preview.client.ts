// 主题试衣间（2026-12-13 选型用的临时工具）：地址栏加 #themes=1 打开（记进 localStorage，
// 之后普通页面也有），#themes=0 或选条上的「退出」关掉。只在开发期、只在浏览器侧跑。
// 用 hash 不用 query：canonicalize.ts 的参数白名单会把 ?themes=1 当非法参数 301 掉（D27），
// 而 hash 根本不发给服务器，中间件看不见。给 <html> 挂 data-theme 换的是 themes.css 那一层
// token，不碰 SSR 的 HTML，所以水合和 e2e 都看不到它。
// 风格定稿后：中标主题并进 main.css，这个文件和落选主题一起删。
const STORAGE_FLAG = 'uwu-theme-preview'
const STORAGE_THEME = 'uwu-theme'

const themes = [
  { id: 'default', label: '默认 紫粉' },
  { id: 'vhs', label: '录像带 1988' },
  { id: 'mcm', label: '中古广告' },
  { id: 'aero', label: '水晶气泡' },
  { id: 'catalog', label: '复古目录' },
  { id: 'riso', label: '油印Zine' },
  { id: 'wafu', label: '和风' },
  { id: 'terminal', label: '终端' },
  { id: 'store', label: '密集货架' },
  { id: 'brutal', label: '粗野主义' },
  { id: 'swiss', label: '瑞士' },
  { id: 'collector', label: '书房' },
  { id: 'clay', label: '软陶黏土' },
  { id: 'blueprint', label: '工程蓝图' },
  { id: 'citypop', label: 'City Pop' },
  { id: 'sketch', label: '铅笔线稿' },
  { id: 'noir', label: '午夜爵士' },
  { id: 'kraft', label: '牛皮纸' },
  { id: 'ivy', label: '常春藤' },
  { id: 'ice', label: '冷光银蓝' },
]

export default defineNuxtPlugin((nuxtApp) => {
  if (!import.meta.dev) return

  const flag = /^#themes=(0|1)$/.exec(window.location.hash)?.[1]
  if (flag === '0') window.localStorage.removeItem(STORAGE_FLAG)
  else if (flag === '1') window.localStorage.setItem(STORAGE_FLAG, '1')
  if (!window.localStorage.getItem(STORAGE_FLAG)) return

  const saved = window.localStorage.getItem(STORAGE_THEME)
  const apply = (id: string) => {
    if (id === 'default') delete document.documentElement.dataset.theme
    else document.documentElement.dataset.theme = id
    window.localStorage.setItem(STORAGE_THEME, id)
  }
  // 纯 html 属性、在 Vue 的水合树之外，提前挂不会引起水合冲突
  if (saved && saved !== 'default') apply(saved)

  nuxtApp.hook('app:mounted', () => {
    const bar = document.createElement('div')
    bar.className = 'theme-bar'
    const label = document.createElement('span')
    label.className = 'theme-bar__label'
    label.textContent = 'theme'
    bar.append(label)

    const current = saved ?? 'default'
    for (const t of themes) {
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.className = 'theme-bar__btn'
      btn.dataset.active = String(t.id === current)
      btn.textContent = t.label
      btn.addEventListener('click', () => {
        apply(t.id)
        for (const b of bar.querySelectorAll<HTMLButtonElement>('.theme-bar__btn')) {
          b.dataset.active = 'false'
        }
        btn.dataset.active = 'true'
      })
      bar.append(btn)
    }

    const quit = document.createElement('button')
    quit.type = 'button'
    quit.className = 'theme-bar__btn theme-bar__quit'
    quit.textContent = '✕ 退出'
    quit.addEventListener('click', () => {
      window.localStorage.removeItem(STORAGE_FLAG)
      window.localStorage.removeItem(STORAGE_THEME)
      delete document.documentElement.dataset.theme
      bar.remove()
    })
    bar.append(quit)

    document.body.append(bar)
  })
})
