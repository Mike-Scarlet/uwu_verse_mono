<script setup lang="ts">
import type { MediaCard } from '~/generated/api'

// 媒体卡片：铺开媒体时用的那一块，缩略图加作品名称（第 8 节）。
// 里面没有脚本单元（D51），所以 schema 不会递归。
defineProps<{ media: MediaCard }>()
</script>

<template>
  <article class="media-card">
    <!-- 缩略图的盒子定了宽高比，标题和创作者在下面。tag 页后做，这里只列文字 -->
    <MediaThumb :src="media.thumbnail_url" class="media-card__thumb" />
    <h3 class="media-card__title">
      <NuxtLink :to="`/media/${media.id}`">{{ media.title }}</NuxtLink>
    </h3>
    <p class="media-card__meta">
      <span class="badge">{{ labelMediaType(media.media_type) }}</span>
      <NuxtLink :to="`/media_creator/${media.media_creator.id}`" class="media-card__creator">
        {{ media.media_creator.name }}
      </NuxtLink>
    </p>
    <ul v-if="media.tags.length" class="tag-list">
      <li v-for="tag in media.tags" :key="tag.id" class="tag">{{ tag.name }}</li>
    </ul>
  </article>
</template>

<style scoped>
.media-card {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.media-card__title {
  font-size: 0.95rem;
  line-height: 1.35;
}

.media-card__title a {
  color: var(--color-text);
}

.media-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8rem;
}
</style>
