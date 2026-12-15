<script setup lang="ts">
import { listScriptUnits } from '~/generated/api'

// 首页（D19）：最新脚本，最新的在前，可以翻页。每条是脚本单元卡片（媒体卡片当封面），网格铺开。
// 搜索框在页眉里（SiteHeader），所有页面同一个位置。
// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
definePageMeta({ key: (route) => route.fullPath })

const route = useRoute()
const page = pageNumber(route.query.page)
const data = await useApi(`home:p${page}`, (api) =>
  listScriptUnits({ client: api, query: { page }, throwOnError: true }),
)

const heading = computed(() => (page > 1 ? `Latest scripts, page ${page}` : 'uwuverse'))
const description = 'Funscript and Vorze scripts, with the media they are made for. The latest first.'

useSeoMeta({
  title: () => (page > 1 ? heading.value : undefined),
  description,
  ogTitle: heading,
  ogDescription: description,
})
</script>

<template>
  <div>
    <header class="page-head">
      <h1 class="page-title">Latest scripts</h1>
      <span class="page-head__count">{{ data.total_items }} scripts</span>
    </header>
    <p v-if="data.items.length === 0" class="empty-state">
      <AppIcon name="sparkle" :size="16" />
      <span>No scripts yet.</span>
    </p>
    <ol v-else class="script-list script-list--grid">
      <li v-for="unit in data.items" :key="unit.id">
        <ScriptUnitBlock :unit="unit" show-media layout="card" />
      </li>
    </ol>
    <PaginationNav :page="data.page" :total-pages="data.total_pages" />
  </div>
</template>
