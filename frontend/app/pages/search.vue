<script setup lang="ts">
import type { Ref } from 'vue'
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
            <MediaCard :media="media" />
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
        <ul class="search-page__creators">
          <li v-for="creator in results.media_creators" :key="creator.id">
            <!-- 只给名字的链接，站外链接不出（showLinks 见 CreatorSummary） -->
            <CreatorSummary :creator="creator" kind="media_creator" heading="h3" :show-links="false" />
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
            <CreatorSummary :creator="creator" kind="script_creator" heading="h3" :show-links="false" />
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

/* 一位创作者一张卡，宽屏两列；摘要块自己的排版不变，卡片只管外观 */
.search-page__creators {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(22rem, 100%), 1fr));
  gap: 1rem;
}

.search-page__creators > li {
  padding: 1.1rem 1.25rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
}
</style>
