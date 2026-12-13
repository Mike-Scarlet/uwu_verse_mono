<script setup lang="ts">
import type { CreatorSummary } from '~/generated/api'

// 创作者的站外链接：主页和各平台的主页。单独成块，因为创作者摘要的名字要嵌进别的块的标题里，
// 而标题和 <p> 里放不了列表——浏览器解析到 <ul> 会把外层标签提前闭合，页面激活时两边就对不上。
// 什么链接都没有就什么都不出。样式是胶囊按钮：主页用地球图标，平台用外链图标。
defineProps<{ creator: CreatorSummary }>()
</script>

<template>
  <ul v-if="creator.homepage_url || creator.platforms.length" class="creator-links">
    <li v-if="creator.homepage_url">
      <a :href="creator.homepage_url" target="_blank" rel="nofollow noopener" class="creator-links__link">
        <AppIcon name="globe" :size="13" />
        <span>Homepage</span>
      </a>
    </li>
    <li v-for="platform in creator.platforms" :key="platform.platform">
      <a :href="platform.url" target="_blank" rel="nofollow noopener" class="creator-links__link">
        <AppIcon name="external" :size="12" />
        <span>{{ labelPlatform(platform.platform) }}</span>
      </a>
    </li>
  </ul>
</template>

<style scoped>
.creator-links {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

.creator-links__link {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.24rem 0.7rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-pill);
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 0.78rem;
  font-weight: 600;
  transition:
    border-color 0.15s var(--ease),
    color 0.15s var(--ease);
}

.creator-links__link:hover {
  border-color: var(--color-accent);
  color: var(--color-accent);
}
</style>
