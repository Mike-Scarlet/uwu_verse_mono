<script setup lang="ts">
import type { CreatorSummary } from '~/generated/api'

// 创作者的站外链接：主页和各平台的主页。单独成块，因为创作者摘要的名字要嵌进别的块的标题里，
// 而标题和 <p> 里放不了列表——浏览器解析到 <ul> 会把外层标签提前闭合，页面激活时两边就对不上。
// 什么链接都没有就什么都不出
defineProps<{ creator: CreatorSummary }>()
</script>

<template>
  <ul v-if="creator.homepage_url || creator.platforms.length" class="creator-links">
    <li v-if="creator.homepage_url">
      <a :href="creator.homepage_url" target="_blank" rel="nofollow noopener">Homepage</a>
    </li>
    <li v-for="platform in creator.platforms" :key="platform.platform">
      <a :href="platform.url" target="_blank" rel="nofollow noopener">
        {{ labelPlatform(platform.platform) }}
      </a>
    </li>
  </ul>
</template>

<style scoped>
.creator-links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem 0.9rem;
  font-size: 0.8rem;
}
</style>
