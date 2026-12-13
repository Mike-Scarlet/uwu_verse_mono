<script setup lang="ts">
import type { ScriptUnitBlock } from '~/generated/api'

// 脚本单元块：一个脚本创作者为一个媒体做的脚本集合（契约里的 ScriptUnitBlock）。
// 媒体页、首页、脚本单元页用的都是这一块。
// showMedia：把所属的媒体卡片带出来。首页和脚本单元页要；媒体页上媒体自己的信息就在旁边，不重复。
// showLink：给出去脚本单元页的链接。脚本单元页自己不带，别的地方都带，不然那页没有入口
// heading：块里那行标题用什么标签，跟着所在页面的层级走
// layout：row 是横排（详情页、媒体页的列表里用），card 是竖排（首页的卡片网格用，
// 媒体卡片铺满卡片顶部当封面）
defineProps<{
  unit: ScriptUnitBlock
  showMedia?: boolean
  showLink?: boolean
  heading?: 'h2' | 'h3'
  layout?: 'row' | 'card'
}>()
</script>

<template>
  <article class="script-unit" :class="layout === 'card' ? 'script-unit--card' : 'script-unit--row'">
    <MediaCard
      v-if="showMedia"
      :media="unit.media"
      class="script-unit__media"
      :flat="layout === 'card'"
      :ratio="layout === 'card' ? '16 / 9' : undefined"
    />
    <div class="script-unit__body">
      <div class="script-unit__head">
        <span class="script-unit__avatar" aria-hidden="true">{{ unit.script_creator.name.charAt(0).toUpperCase() }}</span>
        <component :is="heading ?? 'h3'" class="script-unit__by">
          by
          <NuxtLink :to="`/script_creator/${unit.script_creator.id}`" class="script-unit__creator">
            {{ unit.script_creator.name }}
          </NuxtLink>
        </component>
        <span class="script-unit__date">
          <AppIcon name="calendar" :size="13" />
          <span>{{ unit.published_at ? `Published ${formatDate(unit.published_at)}` : `Added ${formatDate(unit.created_at)}` }}</span>
        </span>
      </div>
      <div class="script-unit__kinds">
        <span v-for="kind in unit.script_kinds" :key="kind" class="badge">
          <span class="badge__dot" :class="`badge__dot--${kind}`" aria-hidden="true" />{{ labelScriptKind(kind) }}
        </span>
        <span v-if="unit.script_kinds.length === 0" class="badge">Unknown script type</span>
      </div>
      <ul class="script-unit__posts">
        <li v-for="post in unit.posts" :key="post.url" class="script-unit__post">
          <a :href="post.url" target="_blank" rel="nofollow noopener" class="script-unit__post-link">
            <AppIcon name="external" :size="12" />
            <span>{{ labelPlatform(post.platform) }}</span>
          </a>
          <span class="badge" :class="post.is_free ? 'badge--free' : 'badge--paid'">
            {{ post.is_free ? 'Free' : 'Paid' }}
          </span>
        </li>
      </ul>
      <NuxtLink v-if="showLink" :to="`/script/${unit.id}`" class="script-unit__page">
        Script page
        <AppIcon name="arrow-right" :size="13" />
      </NuxtLink>
    </div>
  </article>
</template>

<style scoped>
.script-unit {
  min-width: 0;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
  transition:
    transform 0.18s var(--ease),
    box-shadow 0.18s var(--ease),
    border-color 0.18s var(--ease);
}

/* 横排：详情页、媒体页的列表里用，媒体卡片（要出的话）在左 */
.script-unit--row {
  display: flex;
  gap: 1.1rem;
  padding: 1rem;
}

.script-unit--row .script-unit__media {
  flex: 0 0 10.5rem;
}

/* 竖排：首页的网格卡，媒体卡片铺满顶部当封面 */
.script-unit--card {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
}

.script-unit--card:hover {
  border-color: color-mix(in srgb, var(--color-accent) 30%, var(--color-border));
  box-shadow: var(--shadow-md);
  transform: translateY(-3px);
}

.script-unit--card .script-unit__media :deep(.thumb) {
  border-radius: var(--radius-lg) var(--radius-lg) 0 0;
}

.script-unit--card .script-unit__body {
  flex: 1;
  padding: 0.85rem 0.9rem 1rem;
  border-top: 1px solid var(--color-border);
}

.script-unit__body {
  display: flex;
  flex-direction: column;
  flex: 1;
  gap: 0.55rem;
  min-width: 0;
}

.script-unit__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.script-unit__avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 1.6rem;
  height: 1.6rem;
  border-radius: 999px;
  background: linear-gradient(135deg, var(--color-accent), var(--color-accent-2));
  color: #fff;
  font-size: 0.75rem;
  font-weight: 800;
}

.script-unit__by {
  font-size: 0.95rem;
  font-weight: 600;
}

.script-unit__creator {
  color: var(--color-text);
}

.script-unit__creator:hover {
  color: var(--color-accent);
}

.script-unit__date {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  margin-left: auto;
  color: var(--color-muted);
  font-size: 0.75rem;
  white-space: nowrap;
}

.script-unit__kinds {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.script-unit__posts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem 0.5rem;
}

.script-unit__post {
  display: flex;
  align-items: center;
  gap: 0.4rem;
}

.script-unit__post-link {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.18rem 0.6rem;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 0.78rem;
  font-weight: 600;
  transition:
    border-color 0.15s var(--ease),
    color 0.15s var(--ease);
}

.script-unit__post-link:hover {
  border-color: var(--color-accent);
  color: var(--color-accent);
}

.script-unit__page {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  align-self: flex-start;
  padding: 0.28rem 0.8rem;
  border: 1px solid color-mix(in srgb, var(--color-accent) 40%, var(--color-border));
  border-radius: 999px;
  background: var(--color-accent-tint);
  color: var(--color-accent);
  font-size: 0.78rem;
  font-weight: 700;
}

.script-unit__page:hover {
  border-color: var(--color-accent);
  color: var(--color-accent-strong);
}

@media (max-width: 30rem) {
  .script-unit--row {
    flex-direction: column;
  }

  .script-unit--row .script-unit__media {
    flex: none;
  }
}
</style>
