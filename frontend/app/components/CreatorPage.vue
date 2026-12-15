<script setup lang="ts">
import { getMediaCreator, getScriptCreator, listMediaCreatorMedia, listScriptCreatorMedia } from '~/generated/api'

// 两类创作者页共用：上面是创作者摘要，下面平铺他的媒体（每张是媒体卡片），可以翻页（第 8 节）。
// 两页只差调哪两个接口、名字链到哪一类页面，所以做成一个块，由页面告诉它是哪一类
const props = defineProps<{ kind: 'media_creator' | 'script_creator' }>()

const route = useRoute()
const id = parseId(route.params.id)
if (id === null) throw createError({ statusCode: 404 })
const page = pageNumber(route.query.page)

const [creator, list] = await Promise.all([
  useApi(`${props.kind}:${id}`, (api) =>
    props.kind === 'media_creator'
      ? getMediaCreator({ client: api, path: { id }, throwOnError: true })
      : getScriptCreator({ client: api, path: { id }, throwOnError: true }),
  ),
  useApi(`${props.kind}-media:${id}:p${page}`, (api) =>
    props.kind === 'media_creator'
      ? listMediaCreatorMedia({ client: api, path: { id }, query: { page }, throwOnError: true })
      : listScriptCreatorMedia({ client: api, path: { id }, query: { page }, throwOnError: true }),
  ),
])

const description = computed(() =>
  props.kind === 'media_creator'
    ? `Media by ${creator.value.name} with scripts.`
    : `Media that ${creator.value.name} has written scripts for.`,
)

useSeoMeta({
  title: () => creator.value.name,
  description,
  ogTitle: () => creator.value.name,
  ogDescription: description,
})
</script>

<template>
  <div>
    <header class="creator-page__head">
      <CreatorSummary :creator="creator" :kind="kind" heading="h1" />
      <p class="creator-page__count">
        <AppIcon :name="kind === 'media_creator' ? 'film' : 'play'" :size="14" />
        <span>{{ list.total_items }} media</span>
      </p>
    </header>

    <p v-if="list.items.length === 0" class="empty-state">
      <AppIcon name="sparkle" :size="16" />
      <span>{{ kind === 'media_creator' ? 'No media yet.' : 'No scripts yet.' }}</span>
    </p>
    <ul v-else class="card-grid">
      <li v-for="media in list.items" :key="media.id">
        <!-- 卡片走封面姿势（2026-12-15 站长定：靠齐首页封面墙的语言，tag 收进媒体页）。
             脚本创作者页的卡片点进媒体落他自己的范围（D15，2026-12-15 站长定：
             「Only scripts by」药丸退役，入口就这一处），社团名是变化的信息留着；
             媒体创作者页不带范围落全量页，社团名每卡都重复还自指本页，关掉 -->
        <MediaCard
          :media="media"
          cover
          :show-creator="kind !== 'media_creator'"
          :author="kind === 'script_creator' ? creator.id : undefined"
        />
      </li>
    </ul>

    <PaginationNav :page="list.page" :total-pages="list.total_pages" />
  </div>
</template>

<style scoped>
.creator-page__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1rem 1.5rem;
  margin-bottom: 1.6rem;
  padding: 1.15rem 1.25rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
}

.creator-page__count {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-left: auto;
  padding: 0.3rem 0.8rem;
  border-radius: var(--radius-pill);
  background: var(--color-surface-muted);
  color: var(--color-muted);
  font-size: 0.8rem;
  font-weight: 600;
  white-space: nowrap;
}

.card-grid {
  margin-bottom: 0.75rem;
}
</style>
