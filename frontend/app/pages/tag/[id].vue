<script setup lang="ts">
import { getTag, listTagMedia } from '~/generated/api'

// tag 页（D61）：tag 名，加平铺挂它的媒体（第 8 节）。路由按 id 走，不按名字（D25）。
// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
definePageMeta({ key: (route) => route.fullPath })

const route = useRoute()
const id = parseId(route.params.id)
if (id === null) throw createError({ statusCode: 404 })
const page = pageNumber(route.query.page)

const [tag, list] = await Promise.all([
  useApi(`tag:${id}`, (api) => getTag({ client: api, path: { id }, throwOnError: true })),
  useApi(`tag-media:${id}:p${page}`, (api) =>
    listTagMedia({ client: api, path: { id }, query: { page }, throwOnError: true }),
  ),
])

const description = computed(() => `Media tagged ${tag.value.name}.`)

useSeoMeta({
  title: () => tag.value.name,
  description,
  ogTitle: () => tag.value.name,
  ogDescription: description,
})
</script>

<template>
  <div>
    <header class="page-head">
      <h1 class="page-title">{{ tag.name }}</h1>
      <p class="tag-page__count">
        <AppIcon name="film" :size="14" />
        <span>{{ list.total_items }} media</span>
      </p>
    </header>

    <p v-if="list.items.length === 0" class="empty-state">
      <AppIcon name="sparkle" :size="16" />
      <span>No media yet.</span>
    </p>
    <ul v-else class="card-grid">
      <li v-for="media in list.items" :key="media.id">
        <!-- 卡片走封面姿势（2026-12-15 站长定），和创作者页一种语言；社团名不是自指信息，留着 -->
        <MediaCard :media="media" cover />
      </li>
    </ul>

    <PaginationNav :page="list.page" :total-pages="list.total_pages" />
  </div>
</template>

<style scoped>
/* 计数药丸和创作者页的同一个样子；挂 .page-head 的基线上，垂直居中一点 */
.tag-page__count {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  align-self: center;
  margin-left: auto;
  padding: 0.3rem 0.8rem;
  border-radius: var(--radius-pill);
  background: var(--color-surface-muted);
  color: var(--color-muted);
  font-size: 0.8rem;
  font-weight: 600;
  white-space: nowrap;
}
</style>
