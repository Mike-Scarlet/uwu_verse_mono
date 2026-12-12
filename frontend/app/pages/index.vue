<script setup lang="ts">
import { listScriptUnits } from '~/generated/api'

// 首页（D19）：最新脚本，最新的在前，可以翻页。每条是脚本单元块，带所属的媒体卡片。
// 搜索框到第 6 步和搜索结果页一起加。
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
    <h1 class="page-title">Latest scripts</h1>
    <p v-if="data.items.length === 0" class="empty-note">No scripts yet.</p>
    <ol v-else class="script-list">
      <li v-for="unit in data.items" :key="unit.id">
        <ScriptUnitBlock :unit="unit" show-media show-link />
      </li>
    </ol>
    <PaginationNav :page="data.page" :total-pages="data.total_pages" />
  </div>
</template>
