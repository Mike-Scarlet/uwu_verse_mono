# 发布前的展示面 roadmap

2026-12-16 记。展示面 MVP 已收口（第 7 步验收过，D60），下面这些不挡 MVP，发布前处理。灌数据侧（写侧、爬虫回灌）另线推进，不在本文件。搜索结果的进行中骨架已经做了（2026-12-16），不在此列。

## 收录三件套（发布前）

给搜索引擎的收录入口和指令，现在一样都没有。做的时候按下面的顺序，前面的给后面的打地基：

1. **站点的绝对地址配置**。后面每一样都要它：`runtimeConfig` 加 `siteUrl`（服务端用，不进 `public`），值从环境变量 `NUXT_SITE_URL` 进。三处一起改：`frontend/nuxt.config.ts`、`.env.example`、compose 的 `environment:`（部署归 D41 管线，到时候落那第三处）。
2. **canonical 补齐、绝对化**。现在只有媒体页设了 canonical 且是相对地址（`/media/{id}`）：改成绝对地址；首页和两个创作者页补自指的 canonical（翻页的每页自指自己，D52 的页码链接本来就是真链接，爬虫走得通）。顺手补 `og:url`，现在全站没设。
3. **robots.txt**。`frontend/public/robots.txt` 静态文件：全放行 + 一行 Sitemap 指向下面的 sitemap。`/search` **不进** disallow——disallow 了爬虫就不来，看不到 noindex，反而可能收录一个空壳。
4. **`/search` 的 `X-Robots-Tag: noindex` 响应头**。页面里的 noindex meta 是水合后才挂上的（这页 `ssr: false`，源 HTML 是应用壳，D17 的意图对不跑 JS 的爬虫落空）。routeRules 给它配响应头，源 HTML 就带着。做的时候在验收栈（`test-acceptance.sh`）实证响应头真的出来了——routeRules 的 headers 只在生产构建生效，和 swr 同一档。
5. **sitemap.xml**。`frontend/server/routes/sitemap.xml.ts`：用现有的 `GET /api/script_units` 翻页枚举，每个单元自带媒体 id、媒体创作者 id、脚本创作者 id，lastmod 取各记录最新的 `published_at`；routeRules 给个小时级的 swr。robots.txt 指向它。
   覆盖不到的要认：没挂任何脚本的作品和它们的媒体创作者，现在没有接口能枚举出来，这部分只能等以后有全局媒体列表接口再补。有脚本的主体先全覆盖。

## 小件（发布前，做三件套时顺手捎上）

- **媒体页大图的 alt**。`MediaThumb` 现在一律 `alt=""`——装饰图口径，卡片和媒体页旁边都有可见标题，读屏不该重复播报，这个口径保持。唯一想开口的是媒体页那张大图：给 `alt=作品名`，吃 Google 图片搜索的流量。
- **翻页后的焦点管理**。滚动回顶（`app/router.options.ts`）、`rel=prev/next`、`aria-current` 都已有了；剩的缺口是导航后焦点落在被删掉的链接上，读屏用户收不到「页面换了内容」的信号。路由参数变化后把焦点交给正文 h1（给它 `tabindex="-1"`），首次加载不动焦点。
