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
    </header>

    <p v-if="list.items.length === 0" class="empty-note">
      {{ kind === 'media_creator' ? 'No media yet.' : 'No scripts yet.' }}
    </p>
    <ul v-else class="card-grid">
      <li v-for="media in list.items" :key="media.id">
        <MediaCard :media="media" />
      </li>
    </ul>

    <PaginationNav :page="list.page" :total-pages="list.total_pages" />
  </div>
</template>

<style scoped>
.creator-page__head {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  margin-bottom: 1.5rem;
}

.card-grid {
  margin-bottom: 0.5rem;
}
</style>
