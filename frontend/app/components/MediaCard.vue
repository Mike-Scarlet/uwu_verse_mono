<script setup lang="ts">
import type { MediaCard } from '~/generated/api'

// 媒体卡片：铺开媒体时用的那一块，缩略图加作品名称（第 8 节）。
// 里面没有脚本单元（D51），所以 schema 不会递归。
// flat：去掉卡片自身的边框底色（嵌在别的卡片里、由外层管外观时用）。
// cover：封面姿势（2026-12-15 站长定：创作者页和搜索的媒体卡靠齐首页封面墙的语言）——
//   无框、tag 不上卡（全量在媒体页）、类型徽章收进标题行右端只留彩色图标（2026-12-15 站长定
//   「左标题右标记」，图标方案首页 2026-12-14 定）、标题链接抻开盖住整卡，悬停封面放大。
//   首页那面墙不在此列：那里是脚本单元卡包着 flat 的媒体卡，摆法归 main.css 的「首页的封面
//   墙」，两边样子保持一致但 CSS 各住各家。
// showCreator：带不带社团名。默认带；媒体创作者页传 false——每卡都重复、链接还自指本页。
//   默认 true 得 withDefaults 给：纯 Boolean 的 prop 不传会被 Vue 铸成 false 不是 undefined
//   （CreatorSummary 上踩过一整轮）。
// author：脚本创作者 id（D15）。script creator 页的卡片带它，点进媒体落在他自己的范围
// （媒体创作者页和首页不传，落全量页）。整卡可点走的就是标题这个链接，query 跟着它走。
const props = withDefaults(
  defineProps<{
    media: MediaCard
    flat?: boolean
    cover?: boolean
    showCreator?: boolean
    author?: number
  }>(),
  { showCreator: true },
)

const mediaLink = computed(() => ({
  path: `/media/${props.media.id}`,
  query: props.author === undefined ? undefined : { author: String(props.author) },
}))
</script>

<template>
  <article class="media-card" :class="cover ? 'media-card--cover' : flat ? 'media-card--flat' : ''">
    <!-- 缩略图的盒子定了宽高比，标题和创作者在下面。tag 页后做，这里只列文字 -->
    <MediaThumb :src="media.thumbnail_url" class="media-card__thumb" />
    <h3 class="media-card__title">
      <NuxtLink :to="mediaLink">{{ media.title }}</NuxtLink>
      <!-- cover 姿势的类型徽章收进标题行右端（2026-12-15 站长定的）：左标题右标记，和首页墙
           「文字在左、属性徽章贴右」同一个节奏；只出图标（首页 2026-12-14 定的图标方案） -->
      <span v-if="cover" class="badge" :class="`badge--${media.media_type}`">
        <AppIcon :name="iconForMediaType(media.media_type)" :size="12" />
      </span>
    </h3>
    <p v-if="!cover || showCreator" class="media-card__meta">
      <!-- 盒卡姿势的类型徽章带文字；封面墙的图标化规则在 main.css 的封面墙段 -->
      <span v-if="!cover" class="badge" :class="`badge--${media.media_type}`">
        <AppIcon :name="iconForMediaType(media.media_type)" :size="12" />
        <span class="badge__label">{{ labelMediaType(media.media_type) }}</span>
      </span>
      <NuxtLink
        v-if="showCreator"
        :to="`/media_creator/${media.media_creator.id}`"
        class="media-card__creator"
      >
        <!-- cover 姿势的社团行用首页同款记号：users=社团；名字超宽自己截断 -->
        <AppIcon v-if="cover" name="users" :size="13" />
        <span class="media-card__creator-name">{{ media.media_creator.name }}</span>
      </NuxtLink>
    </p>
    <ul v-if="!cover && media.tags.length" class="tag-list">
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

/* 封面姿势（cover）：无框，封面为主，标题和 meta 直接坐在页面底色上（首页封面墙同款语言）。
   悬停不抬整卡，封面自己放大、影子抬一档（墙的动作）；无框后缩略图自己带影子。
   标题降到墙的字号；标题链接抻开盖住整张卡（封面点下去就是媒体页），meta 行压在它上面，
   社团名才点得动。deep：thumb 的结构归 MediaThumb 管，scoped 穿不进去 */
.media-card--cover {
  position: relative;
  padding: 0;
  border: 0;
  background: none;
  box-shadow: none;
}

.media-card--cover:hover {
  border-color: transparent;
  box-shadow: none;
  transform: none;
}

.media-card--cover :deep(.thumb) {
  box-shadow: var(--shadow-sm);
}

.media-card--cover :deep(.thumb__img) {
  transition: transform 0.4s var(--ease);
}

.media-card--cover:hover :deep(.thumb) {
  box-shadow: var(--shadow-md);
}

.media-card--cover:hover :deep(.thumb__img) {
  transform: scale(1.05);
}

/* 标题行：左标题右类型徽章（margin-left:auto 贴右，首页墙同款节奏）；两行标题时徽章垂直居中，
   标题自己可以收窄换行 */
.media-card--cover .media-card__title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.85rem;
}

.media-card--cover .media-card__title a {
  min-width: 0;
}

.media-card--cover .media-card__title .badge {
  flex: none;
  margin-left: auto;
  padding: 0.2rem 0.4rem;
}

.media-card--cover .media-card__title .badge--audio svg {
  color: var(--color-accent);
}

.media-card--cover .media-card__title .badge--video svg {
  color: var(--color-accent-2);
}

/* 标题的链接抻开盖住整张卡（首页墙同款）：封面点下去就是媒体页；meta 行压在它上面，社团名才点得动 */
.media-card--cover .media-card__title a::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: 1;
}

.media-card--cover .media-card__meta {
  position: relative;
  z-index: 2;
}

.media-card--cover .media-card__creator {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  min-width: 0;
  overflow: hidden;
  font-size: 0.75rem;
}

.media-card--cover .media-card__creator svg {
  flex: none;
  color: var(--color-muted);
}

.media-card--cover .media-card__creator-name {
  overflow: hidden;
  color: var(--color-muted);
  white-space: nowrap;
  text-overflow: ellipsis;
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
