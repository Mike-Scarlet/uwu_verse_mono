<script setup lang="ts">
import type { Directive, Ref } from 'vue'
import type { SearchResults } from '~/generated/api'
import { search } from '~/generated/api'

// 搜索结果页（D20）：媒体、两类创作者各给最前面的几条。不烤（D17）：nuxt.config.ts 里 ssr: false，
// 正文在浏览器里渲染，不进页面缓存。搜索框在页眉里（SiteHeader），带着当前词，这页正文不放第二个。
// 页面按完整地址重建：换了词就重新取数，和首页翻页同一个做法
definePageMeta({ key: (route) => route.fullPath })

const route = useRoute()
// 进页面的参数在 server/middleware/canonicalize.ts 里清过：q 在的话一定是去过首尾空白的字符串
const q = typeof route.query.q === 'string' ? route.query.q : ''

// 不带词的 /search 只出提示，不调接口：契约里 q 是必填的
const results: Ref<SearchResults | null> =
  q === ''
    ? ref<SearchResults | null>(null)
    : await useApi(`search:${q}`, (api) => search({ client: api, query: { q }, throwOnError: true }))

const isEmpty = computed(() => {
  const found = results.value
  return !found || (found.media.length === 0 && found.media_creators.length === 0 && found.script_creators.length === 0)
})

// 名字超宽被裁掉时才亮的两样：右缘渐隐（--truncated 类）和原生 tip（title 挂全名）。
// 截断与否客户端量（scrollWidth 对 clientWidth），指令的 mounted 只在浏览器跑，不会水合不一致；
// 列宽跟着窗口变，ResizeObserver 盯着量。名字短的两样都不出现。
const truncObservers = new WeakMap<HTMLElement, ResizeObserver>()
const vTruncTip: Directive<HTMLElement> = {
  mounted(el) {
    const apply = () => {
      const truncated = el.scrollWidth > el.clientWidth
      el.classList.toggle('creator-row__text--truncated', truncated)
      if (truncated) el.setAttribute('title', el.textContent?.trim() ?? '')
      else el.removeAttribute('title')
    }
    apply()
    const observer = new ResizeObserver(apply)
    observer.observe(el)
    truncObservers.set(el, observer)
  },
  unmounted(el) {
    truncObservers.get(el)?.disconnect()
    truncObservers.delete(el)
  },
}

// 接口不给总数：一组给满了（条数等于 limit）就还有没列出来的，计数后面加个加号
const count = (n: number) => (n === results.value?.limit ? `${n}+` : `${n}`)

useSeoMeta({
  // 搜索结果页不给搜索引擎收录（D17）
  robots: 'noindex',
  title: () => (q === '' ? 'Search' : `Results for “${q}”`),
})
</script>

<template>
  <div>
    <header class="page-head">
      <h1 class="page-title">{{ q === '' ? 'Search' : `Results for “${q}”` }}</h1>
    </header>

    <p v-if="!results" class="search-page__hint">
      Try a media title, a product code like SSIS-001, or a creator name.
    </p>
    <p v-else-if="isEmpty" class="empty-state">
      <AppIcon name="sparkle" :size="16" />
      <span>No results. Try fewer words or a different spelling.</span>
    </p>
    <template v-else>
      <!-- 空的组不显示：搜一位创作者时另外两组都是空的，三行「没有」只是噪音。id 在 section 上，
           小标题另有一个 id 给 aria-labelledby 用 -->
      <section v-if="results.media.length" id="search-page-media" class="search-page__group" aria-labelledby="search-page-media-title">
        <h2 id="search-page-media-title" class="search-page__heading">
          Media <span class="search-page__count">{{ count(results.media.length) }}</span>
        </h2>
        <ul class="card-grid">
          <li v-for="media in results.media" :key="media.id">
            <!-- 封面姿势（2026-12-15 站长定）：和创作者页、首页的封面墙一种语言；社团名是变化的信息，留着 -->
            <MediaCard :media="media" cover />
          </li>
        </ul>
      </section>

      <section
        v-if="results.media_creators.length"
        id="search-page-media-creators"
        class="search-page__group"
        aria-labelledby="search-page-media-creators-title"
      >
        <h2 id="search-page-media-creators-title" class="search-page__heading">
          Media creators <span class="search-page__count">{{ count(results.media_creators.length) }}</span>
        </h2>
        <!-- 创作者组不用 CreatorSummary 整块（2026-12-15 站长定的紧凑卡）：那块的字号是创作者页
             h1 的尺度，名字一长整个文字块被 wrap 挤到头像下面竖排，和短名卡横排混在一排参差，
             等高拉伸还把空白放大。这里头像名字永远并排，名字超宽截断（右缘渐隐、悬停出全名
             的 tip，见 vTruncTip），卡片高度一致；角色小字不要（组标题已经说了）；
             只给名字的链接，站外主页在创作者页上还有 -->
        <ul class="search-page__creators">
          <li v-for="creator in results.media_creators" :key="creator.id">
            <h3 class="creator-row">
              <NuxtLink :to="`/media_creator/${creator.id}`" class="creator-row__link">
                <span class="creator-row__avatar" aria-hidden="true">{{ creator.name.charAt(0).toUpperCase() }}</span>
                <span class="creator-row__text" v-trunc-tip>{{ creator.name }}</span>
              </NuxtLink>
            </h3>
          </li>
        </ul>
      </section>

      <section
        v-if="results.script_creators.length"
        id="search-page-script-creators"
        class="search-page__group"
        aria-labelledby="search-page-script-creators-title"
      >
        <h2 id="search-page-script-creators-title" class="search-page__heading">
          Script creators <span class="search-page__count">{{ count(results.script_creators.length) }}</span>
        </h2>
        <ul class="search-page__creators">
          <li v-for="creator in results.script_creators" :key="creator.id">
            <h3 class="creator-row">
              <NuxtLink :to="`/script_creator/${creator.id}`" class="creator-row__link">
                <span class="creator-row__avatar" aria-hidden="true">{{ creator.name.charAt(0).toUpperCase() }}</span>
                <span class="creator-row__text" v-trunc-tip>{{ creator.name }}</span>
              </NuxtLink>
            </h3>
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>

<style scoped>
.search-page__hint {
  color: var(--color-muted);
}

.search-page__group {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  margin-bottom: 2.25rem;
}

/* 小标题和媒体块里的 Scripts 小标题同一个样子；计数是枚小药丸 */
.search-page__heading {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  font-size: 1.15rem;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.search-page__count {
  padding: 0.1rem 0.6rem;
  border-radius: var(--radius-pill);
  background: var(--color-surface-muted);
  color: var(--color-muted);
  font-size: 0.75rem;
  font-weight: 600;
}

/* 紧凑卡：头像名字并排不换姿势，名字一律单行截断，卡片因此一样高；
   列宽收窄到文字卡的尺度；悬停的样子和媒体卡一致（整卡抬起，名字点色） */
.search-page__creators {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
  gap: 1rem;
}

.search-page__creators > li {
  padding: 0.75rem 0.9rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
  transition:
    transform 0.18s var(--ease),
    box-shadow 0.18s var(--ease),
    border-color 0.18s var(--ease);
}

.search-page__creators > li:hover {
  border-color: color-mix(in srgb, var(--color-accent) 35%, var(--color-border));
  box-shadow: var(--shadow-md);
  transform: translateY(-2px);
}

.creator-row {
  margin: 0;
}

.creator-row__link {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  min-width: 0;
}

.creator-row__avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  border-radius: var(--radius-pill);
  background: var(--brand-gradient);
  box-shadow: var(--shadow-sm);
  color: #fff;
  font-size: 1.05rem;
  font-weight: 800;
}

/* 名字一律单行：超宽的截断（卡片高度因此一致），右缘渐隐只给截断的那张卡（vTruncTip 量的），
   渐隐用 mask 淡成透明，不依赖卡片底色 */
.creator-row__text {
  display: block;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  color: var(--color-text);
  font-size: 1.05rem;
  font-weight: 700;
  line-height: 1.3;
  letter-spacing: -0.01em;
}

.creator-row__text--truncated {
  -webkit-mask-image: linear-gradient(to right, #000 calc(100% - 1.5rem), transparent);
  mask-image: linear-gradient(to right, #000 calc(100% - 1.5rem), transparent);
}

.search-page__creators > li:hover .creator-row__text {
  color: var(--color-accent);
}
</style>
