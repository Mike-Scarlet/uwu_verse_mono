// 主题试衣间（2026-12-13 选型用的临时工具）：地址栏加 #themes=1 打开（记进 localStorage，
// 之后普通页面也有），#themes=0 或选条上的「退出」关掉。只在开发期、只在浏览器侧跑。
// 用 hash 不用 query：canonicalize.ts 的参数白名单会把 ?themes=1 当非法参数 301 掉（D27），
// 而 hash 根本不发给服务器，中间件看不见。给 <html> 挂属性换的是 themes.css 那一层，
// 不碰 SSR 的 HTML，所以水合和 e2e 都看不到它。
// 两样东西分开挂：data-theme 是配色和质感，data-skeleton 是骨架（cover：首页卡片改成封面为主）。
// 前 20 套带原骨架，最后四套选中时连带切到 cover；选条上的「骨架」按钮可以给当前这套来回切。
// 风格定稿后：中标主题并进 main.css，这个文件和落选主题一起删。
const STORAGE_FLAG = 'uwu-theme-preview'
const STORAGE_THEME = 'uwu-theme'
const STORAGE_SKELETON = 'uwu-skeleton'

type Skeleton = 'cover'

type Theme = {
  id: string
  label: string
  // group：选条上另起一组，前面插一个小标题
  group?: 'cover'
  // skeleton：选中这套时切到的骨架，不写就是原骨架
  skeleton?: Skeleton
}

const themes: Theme[] = [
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
  // 换骨架的一组：封面为主，不带紫色
  { id: 'cinema', label: '沉浸深色', group: 'cover', skeleton: 'cover' },
  { id: 'clean', label: '干净工具', group: 'cover', skeleton: 'cover' },
  { id: 'neon', label: '潮流夜感', group: 'cover', skeleton: 'cover' },
  { id: 'mochi', label: '柔软可爱', group: 'cover', skeleton: 'cover' },
]

export default defineNuxtPlugin((nuxtApp) => {
  if (!import.meta.dev) return

  const flag = /^#themes=(0|1)$/.exec(window.location.hash)?.[1]
  if (flag === '0') window.localStorage.removeItem(STORAGE_FLAG)
  else if (flag === '1') window.localStorage.setItem(STORAGE_FLAG, '1')
  if (!window.localStorage.getItem(STORAGE_FLAG)) return

  const setTheme = (id: string) => {
    if (id === 'default') delete document.documentElement.dataset.theme
    else document.documentElement.dataset.theme = id
    window.localStorage.setItem(STORAGE_THEME, id)
  }
  const setSkeleton = (id: Skeleton | null) => {
    if (id) document.documentElement.dataset.skeleton = id
    else delete document.documentElement.dataset.skeleton
    window.localStorage.setItem(STORAGE_SKELETON, id ?? '')
  }
  // 纯 html 属性、在 Vue 的水合树之外，提前挂不会引起水合冲突
  const saved = window.localStorage.getItem(STORAGE_THEME)
  if (window.localStorage.getItem(STORAGE_SKELETON) === 'cover') setSkeleton('cover')
  if (saved && saved !== 'default') setTheme(saved)

  nuxtApp.hook('app:mounted', () => {
    let current = saved ?? 'default'

    const bar = document.createElement('div')
    bar.className = 'theme-bar'
    const label = document.createElement('span')
    label.className = 'theme-bar__label'
    label.textContent = 'theme'
    bar.append(label)

    const skeletonBtn = document.createElement('button')
    skeletonBtn.type = 'button'
    skeletonBtn.className = 'theme-bar__btn theme-bar__skeleton'

    // 高亮当前这套，骨架按钮上写清楚现在用的是哪个骨架
    const sync = () => {
      for (const b of bar.querySelectorAll<HTMLButtonElement>('.theme-bar__btn')) {
        b.dataset.active = String(b.dataset.id === current)
      }
      skeletonBtn.textContent =
        document.documentElement.dataset.skeleton === 'cover' ? '骨架：封面为主' : '骨架：原样'
    }

    for (const t of themes) {
      if (t.group === 'cover') {
        const group = document.createElement('span')
        group.className = 'theme-bar__label'
        group.textContent = '封面为主'
        bar.append(group)
      }
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.className = 'theme-bar__btn'
      btn.dataset.id = t.id
      btn.textContent = t.label
      btn.addEventListener('click', () => {
        current = t.id
        setTheme(t.id)
        setSkeleton(t.skeleton ?? null)
        sync()
      })
      bar.append(btn)
    }

    // 给当前这套来回切骨架：想看旧配色配新骨架就点它
    skeletonBtn.addEventListener('click', () => {
      setSkeleton(document.documentElement.dataset.skeleton === 'cover' ? null : 'cover')
      sync()
    })
    bar.append(skeletonBtn)

    const quit = document.createElement('button')
    quit.type = 'button'
    quit.className = 'theme-bar__btn theme-bar__quit'
    quit.textContent = '✕ 退出'
    quit.addEventListener('click', () => {
      for (const key of [STORAGE_FLAG, STORAGE_THEME, STORAGE_SKELETON]) {
        window.localStorage.removeItem(key)
      }
      delete document.documentElement.dataset.theme
      delete document.documentElement.dataset.skeleton
      bar.remove()
    })
    bar.append(quit)

    sync()
    document.body.append(bar)
  })
})
