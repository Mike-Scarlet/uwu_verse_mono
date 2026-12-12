<script setup lang="ts">
import type { ScriptUnitBlock } from '~/generated/api'

// 脚本单元块：一个脚本创作者为一个媒体做的脚本集合（契约里的 ScriptUnitBlock）。
// 媒体页、首页、脚本单元页用的都是这一块。
// showMedia：把所属的媒体卡片带出来。首页和脚本单元页要；媒体页上媒体自己的信息就在旁边，不重复。
// showLink：给出去脚本单元页的链接。脚本单元页自己不带，别的地方都带，不然那页没有入口
// heading：块里那行标题用什么标签，跟着所在页面的层级走
defineProps<{
  unit: ScriptUnitBlock
  showMedia?: boolean
  showLink?: boolean
  heading?: 'h2' | 'h3'
}>()
</script>

<template>
  <article class="script-unit">
    <MediaCard v-if="showMedia" :media="unit.media" class="script-unit__media" />
    <div class="script-unit__body">
      <component :is="heading ?? 'h3'" class="script-unit__by">
        by
        <NuxtLink :to="`/script_creator/${unit.script_creator.id}`" class="script-unit__creator">
          {{ unit.script_creator.name }}
        </NuxtLink>
      </component>
      <CreatorLinks :creator="unit.script_creator" />
      <p class="script-unit__meta">
        <span v-for="kind in unit.script_kinds" :key="kind" class="badge">{{ labelScriptKind(kind) }}</span>
        <span v-if="unit.script_kinds.length === 0" class="badge">Unknown script type</span>
        <span>{{ unit.published_at ? `Published ${formatDate(unit.published_at)}` : `Added ${formatDate(unit.created_at)}` }}</span>
      </p>
      <ul class="script-unit__posts">
        <li v-for="post in unit.posts" :key="post.url" class="script-unit__post">
          <a :href="post.url" target="_blank" rel="nofollow noopener">{{ labelPlatform(post.platform) }}</a>
          <span class="badge" :class="post.is_free ? 'badge--free' : 'badge--paid'">
            {{ post.is_free ? 'Free' : 'Paid' }}
          </span>
        </li>
      </ul>
      <NuxtLink v-if="showLink" :to="`/script/${unit.id}`" class="script-unit__page">Script page</NuxtLink>
    </div>
  </article>
</template>

<style scoped>
.script-unit {
  display: flex;
  gap: 1rem;
  padding: 1rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.script-unit__media {
  flex: 0 0 9rem;
}

.script-unit__body {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
  min-width: 0;
}

.script-unit__by {
  font-size: 1rem;
}

.script-unit__creator {
  color: var(--color-text);
}

.script-unit__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
  color: var(--color-muted);
  font-size: 0.8rem;
}

.script-unit__posts {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem 1rem;
  font-size: 0.875rem;
}

.script-unit__post {
  display: flex;
  align-items: center;
  gap: 0.4rem;
}

.script-unit__page {
  align-self: flex-start;
  font-size: 0.8rem;
}

@media (max-width: 30rem) {
  .script-unit {
    flex-direction: column;
  }

  .script-unit__media {
    flex: none;
    width: 9rem;
  }
}
</style>
