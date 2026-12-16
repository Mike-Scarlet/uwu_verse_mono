<script setup lang="ts">
import { listMedia } from '~/generated/api'

// 「最新媒体」页（D62）三个地址共用的那一块：/media 全部、/media/video、/media/audio。
// 没挂脚本的作品全站唯一的时间线在这里——首页那条只走挂了脚本的单元。
// type 缺省是全部。tab 是真链接，一个类型一个规范地址；页码由 PaginationNav 拼在当前地址上
const props = defineProps<{ type?: 'video' | 'audio' }>()

// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
const route = useRoute()
const page = pageNumber(route.query.page)
const list = await useApi(`media-feed:${props.type ?? 'all'}:p${page}`, (api) =>
  listMedia({ client: api, query: props.type ? { page, type: props.type } : { page }, throwOnError: true }),
)

const kind = computed(() => (props.type === 'video' ? 'videos' : props.type === 'audio' ? 'audio' : 'media'))
const heading = computed(() => (page > 1 ? `Latest ${kind.value}, page ${page}` : `Latest ${kind.value}`))
const description = computed(() => `Latest ${kind.value} on the site, the newest first.`)

useSeoMeta({
  title: () => heading.value,
  description,
  ogTitle: heading,
  ogDescription: description,
})
</script>

<template>
  <div>
    <header class="page-head">
      <h1 class="page-title">{{ heading }}</h1>
      <span class="page-head__count">
        <AppIcon :name="type === 'audio' ? 'music' : 'film'" :size="13" />
        <span>{{ list.total_items }} media</span>
      </span>
    </header>

    <nav class="feed-tabs" aria-label="Media type">
      <NuxtLink
        v-for="tab in [
          { label: 'All', to: '/media', icon: 'sparkle' },
          { label: 'Video', to: '/media/video', icon: 'film' },
          { label: 'Audio', to: '/media/audio', icon: 'music' },
        ]"
        :key="tab.to"
        :to="tab.to"
        class="feed-tabs__tab"
        :class="{ 'feed-tabs__tab--active': route.path === tab.to }"
        :aria-current="route.path === tab.to ? 'page' : undefined"
      >
        <AppIcon :name="tab.icon" :size="13" />
        <span>{{ tab.label }}</span>
      </NuxtLink>
    </nav>

    <p v-if="list.items.length === 0" class="empty-state">
      <AppIcon name="sparkle" :size="16" />
      <span>No media yet.</span>
    </p>
    <ul v-else class="card-grid">
      <li v-for="media in list.items" :key="media.id">
        <!-- 卡片走封面姿势（2026-12-15 站长定），和创作者页、tag 页一种语言；社团名不是自指信息，留着 -->
        <MediaCard :media="media" cover />
      </li>
    </ul>

    <PaginationNav :page="list.page" :total-pages="list.total_pages" />
  </div>
</template>
