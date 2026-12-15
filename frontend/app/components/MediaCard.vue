<script setup lang="ts">
import type { MediaCard } from '~/generated/api'

// 媒体卡片：铺开媒体时用的那一块（第 8 节）。只有两种姿势——带描边底色的盒卡在封面姿势落地的
// 同一天（2026-12-15）退役了：三处铺开的地方（媒体创作者页、脚本创作者页、搜索媒体组）都走
// cover，首页的墙走 flat，盒卡没有调用点。
// 里面没有脚本单元（D51），所以 schema 不会递归。
// flat：嵌在别的卡片里，自己只剩内容的一摞，外观归外层管。现在的用法只有首页封面墙：
//   脚本单元卡包着 flat 的媒体卡，摆法归 main.css 的「首页的封面墙」，meta 行在墙里是
//   display:contents，徽章由墙的 CSS 摆进网格右端（图标化规则也在墙那段）。
// cover：封面姿势（2026-12-15 站长定：创作者页和搜索的媒体卡靠齐首页封面墙的语言）——
//   无框、类型徽章收进标题行右端只留彩色图标（「左标题右标记」，图标方案首页 2026-12-14 定）、
//   标题链接抻开盖住整卡，悬停封面放大。tag 不上卡（全量在媒体页里）。
// showCreator：cover 姿势带不带社团名。默认带；媒体创作者页传 false——每卡都重复、链接还自指
//   本页。默认 true 得 withDefaults 给：纯 Boolean 的 prop 不传会被 Vue 铸成 false 不是 undefined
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
  <article class="media-card" :class="cover ? 'media-card--cover' : 'media-card--flat'">
    <!-- 缩略图的盒子定了宽高比，标题和创作者在下面 -->
    <MediaThumb :src="media.thumbnail_url" class="media-card__thumb" />
    <h3 class="media-card__title">
      <NuxtLink :to="mediaLink">{{ media.title }}</NuxtLink>
      <!-- cover 的类型徽章在标题行右端（2026-12-15 站长定的「左标题右标记」）；flat 的徽章
           在 meta 行里，由墙的 CSS 摆进网格右端。两处都只出图标（首页 2026-12-14 定的方案） -->
      <span v-if="cover" class="badge" :class="`badge--${media.media_type}`">
        <AppIcon :name="iconForMediaType(media.media_type)" :size="12" />
      </span>
    </h3>
    <p v-if="!cover || showCreator" class="media-card__meta">
      <span v-if="!cover" class="badge" :class="`badge--${media.media_type}`">
        <AppIcon :name="iconForMediaType(media.media_type)" :size="12" />
      </span>
      <NuxtLink
        v-if="cover && showCreator"
        :to="`/media_creator/${media.media_creator.id}`"
        class="media-card__creator"
      >
        <!-- cover 的社团行用首页同款记号：users=社团；名字超宽自己截断 -->
        <AppIcon name="users" :size="13" />
        <span class="media-card__creator-name">{{ media.media_creator.name }}</span>
      </NuxtLink>
    </p>
  </article>
</template>

<style scoped>
.media-card {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
  min-width: 0;
  height: 100%;
}

/* 嵌在别的卡片里（首页封面墙）：外观归外层管，高度跟着外层的网格走 */
.media-card--flat {
  height: auto;
}

/* 封面姿势（cover）：无框，封面为主，标题和 meta 直接坐在页面底色上（首页封面墙同款语言）。
   悬停封面放大、影子抬一档（墙的动作）；无框后缩略图自己带影子。
   标题链接抻开盖住整张卡（封面点下去就是媒体页），meta 行压在它上面，社团名才点得动。
   deep：thumb 的结构归 MediaThumb 管，scoped 穿不进去 */
.media-card--cover {
  position: relative;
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
  font-size: 0.85rem;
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
}

.media-card__creator {
  color: var(--color-muted);
  font-weight: 600;
}

.media-card__creator:hover {
  color: var(--color-accent);
}
</style>
