<script setup lang="ts">
import type { MediaCard } from '~/generated/api'

// 媒体卡片：铺开媒体时用的那一块，缩略图加作品名称（第 8 节）。
// 里面没有脚本单元（D51），所以 schema 不会递归。
// flat：去掉卡片自身的边框底色（嵌在别的卡片里、由外层管外观时用）。
// ratio：缩略图宽高比，默认 4:3；首页的单元卡片传 16:9 压扁。
defineProps<{ media: MediaCard; flat?: boolean; ratio?: string }>()
</script>

<template>
  <article class="media-card" :class="flat ? 'media-card--flat' : ''">
    <!-- 缩略图的盒子定了宽高比，标题和创作者在下面。tag 页后做，这里只列文字 -->
    <MediaThumb :src="media.thumbnail_url" :ratio="ratio" class="media-card__thumb" />
    <h3 class="media-card__title">
      <NuxtLink :to="`/media/${media.id}`">{{ media.title }}</NuxtLink>
    </h3>
    <p class="media-card__meta">
      <span class="badge"><AppIcon :name="iconForMediaType(media.media_type)" :size="12" />{{ labelMediaType(media.media_type) }}</span>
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
  gap: 0.55rem;
  min-width: 0;
  height: 100%;
  padding: 0.7rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
  transition:
    transform 0.18s var(--ease),
    box-shadow 0.18s var(--ease),
    border-color 0.18s var(--ease);
}

.media-card:hover {
  border-color: color-mix(in srgb, var(--color-accent) 35%, var(--color-border));
  box-shadow: var(--shadow-md);
  transform: translateY(-2px);
}

/* 嵌在别的卡片里：外观归外层管，自己只剩内容的一摞 */
.media-card--flat {
  height: auto;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: none;
  box-shadow: none;
}

.media-card--flat:hover {
  border-color: transparent;
  box-shadow: none;
  transform: none;
}

.media-card__title {
  font-size: 0.92rem;
  font-weight: 600;
  line-height: 1.35;
}

.media-card__title a {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--color-text);
  overflow-wrap: anywhere;
}

.media-card:hover .media-card__title a {
  color: var(--color-accent);
}

.media-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.78rem;
}

.media-card__creator {
  color: var(--color-muted);
  font-weight: 600;
}

.media-card__creator:hover {
  color: var(--color-accent);
}
</style>
