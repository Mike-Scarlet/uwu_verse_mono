<script setup lang="ts">
import type { MediaBlock, ScriptUnitBlock } from '~/generated/api'

// 媒体块：媒体自己的信息加下载方式，再加这一页要显示的脚本单元（契约里的 MediaBlock）。
// 字段是媒体卡片的全部，只在媒体页和脚本单元页上出，列表里用的是媒体卡片。
// scriptUnits：这一页要显示的脚本单元，媒体页两种范围（D15）在这里就已经筛好了。不传就不出脚本那一节，
// 脚本单元页只要媒体自己的信息（下载方式、tag）。
// scoped：给的脚本单元已经是单个作者的范围，每个单元旁边「只看这位作者」的链接就不用出了。
// heading：标题用什么标签。媒体页上是页面的 h1，脚本单元页上是 h2。
// scope 插槽：脚本那一节上面的一行，媒体页放「现在只看某位作者，看全部」的提示。
const props = defineProps<{
  media: MediaBlock
  scriptUnits?: ScriptUnitBlock[]
  scoped?: boolean
  heading?: 'h1' | 'h2'
}>()

const titleTag = computed(() => props.heading ?? 'h1')
// 小标题比标题低一级：媒体页上标题是 h1、小标题是 h2；脚本单元页上标题是 h2、小标题是 h3
const subheadTag = computed(() => (titleTag.value === 'h1' ? 'h2' : 'h3'))
</script>

<template>
  <article class="media-block">
    <div class="media-block__head">
      <MediaThumb :src="media.thumbnail_url" class="media-block__thumb" />
      <div class="media-block__info">
        <component :is="titleTag" class="media-block__title">{{ media.title }}</component>
        <p class="media-block__meta">
          <span class="badge"><AppIcon :name="iconForMediaType(media.media_type)" :size="12" />{{ labelMediaType(media.media_type) }}</span>
          <!-- 有平台发布时间显示 Published（脚本单元块同款），缺了退回收录时间 Added -->
          <span class="media-block__date">
            <AppIcon name="calendar" :size="13" />
            <span>{{ media.published_at ? `Published ${formatDate(media.published_at)}` : `Added ${formatDate(media.created_at)}` }}</span>
          </span>
        </p>
        <!-- 署名一行带角色图标，和封面墙的社团行同款，「by」两个字就省了 -->
        <p class="media-block__by">
          <AppIcon name="users" :size="13" class="media-block__role" />
          <NuxtLink :to="`/media_creator/${media.media_creator.id}`" class="media-block__creator">
            {{ media.media_creator.name }}
          </NuxtLink>
        </p>
        <CreatorLinks :creator="media.media_creator" />
        <!-- 下载按钮紧跟署名簇，自成一行：没有 Where to get it 小标题了（站长 2026-12-14），
             按钮自己把话说全。tag 沉底做细节 -->
        <ul v-if="media.downloads.length" class="media-block__downloads">
          <li v-for="download in media.downloads" :key="download.url">
            <!-- 推广地址回填了就用它，没有就用原始地址（D57）。推广链接要标 sponsored -->
            <a
              :href="download.affiliate_url ?? download.url"
              target="_blank"
              rel="nofollow sponsored noopener"
              class="btn btn--primary"
            >
              <AppIcon name="download" :size="14" />
              <span>Download on {{ labelPlatform(download.platform) }}</span>
              <AppIcon name="external" :size="12" />
            </a>
          </li>
        </ul>
        <ul v-if="media.tags.length" class="tag-list">
          <li v-for="tag in media.tags" :key="tag.id" class="tag">{{ tag.name }}</li>
        </ul>
      </div>
    </div>

    <section v-if="scriptUnits" class="media-block__section">
      <!-- 不带计数（站长 2026-12-13 拍板）：没必要向外暴露一部作品总共挂了多少脚本 -->
      <component :is="subheadTag" class="media-block__subhead">Scripts</component>
      <slot name="scope" />
      <p v-if="scriptUnits.length === 0" class="empty-note">No scripts yet.</p>
      <ol v-else class="script-list">
        <li v-for="unit in scriptUnits" :key="unit.id" class="media-block__unit">
          <ScriptUnitBlock :unit="unit" show-link />
          <NuxtLink
            v-if="!scoped"
            :to="{ path: `/media/${media.id}`, query: { author: unit.script_creator.id } }"
            class="media-block__scope"
          >
            <AppIcon name="user" :size="12" />
            <span>Only scripts by {{ unit.script_creator.name }}</span>
          </NuxtLink>
        </li>
      </ol>
    </section>
  </article>
</template>

<style scoped>
.media-block {
  display: flex;
  flex-direction: column;
  gap: 2rem;
}

.media-block__head {
  display: grid;
  grid-template-columns: minmax(0, 20rem) minmax(0, 1fr);
  gap: 1.5rem;
  align-items: start;
  padding: 1.25rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
}

.media-block__info {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.7rem;
  min-width: 0;
}

.media-block__title {
  font-size: clamp(1.3rem, 1.1rem + 0.9vw, 1.6rem);
  font-weight: 800;
  line-height: 1.25;
  overflow-wrap: anywhere;
}

.media-block__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  color: var(--color-muted);
  font-size: 0.85rem;
}

.media-block__date {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
}

.media-block__by {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: 0.92rem;
}

.media-block__role {
  color: var(--color-muted);
}

.media-block__creator {
  color: var(--color-text);
  font-weight: 600;
}

.media-block__creator:hover {
  color: var(--color-accent);
}

.media-block__section {
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
}

.media-block__subhead {
  font-size: 1.15rem;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.media-block__downloads {
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
}

.media-block__unit {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}

.media-block__scope {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  align-self: flex-start;
  padding: 0.22rem 0.7rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-pill);
  color: var(--color-muted);
  font-size: 0.8rem;
  font-weight: 600;
  transition:
    border-color 0.15s var(--ease),
    color 0.15s var(--ease);
}

.media-block__scope:hover {
  border-color: var(--color-accent);
  color: var(--color-accent);
}

@media (max-width: 40rem) {
  .media-block__head {
    grid-template-columns: 1fr;
    padding: 1rem;
  }

  .media-block__thumb {
    max-width: 20rem;
  }
}
</style>
