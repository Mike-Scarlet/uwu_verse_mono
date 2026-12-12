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
          <span class="badge">{{ labelMediaType(media.media_type) }}</span>
          <span>Added {{ formatDate(media.created_at) }}</span>
        </p>
        <p class="media-block__by">
          by
          <NuxtLink :to="`/media_creator/${media.media_creator.id}`" class="media-block__creator">
            {{ media.media_creator.name }}
          </NuxtLink>
        </p>
        <CreatorLinks :creator="media.media_creator" />
        <ul v-if="media.tags.length" class="tag-list">
          <li v-for="tag in media.tags" :key="tag.id" class="tag">{{ tag.name }}</li>
        </ul>
        <section v-if="media.downloads.length" class="media-block__section">
          <component :is="subheadTag" class="media-block__subhead">Where to get it</component>
          <ul class="media-block__downloads">
            <li v-for="download in media.downloads" :key="download.url">
              <!-- 推广地址回填了就用它，没有就用原始地址（D57）。推广链接要标 sponsored -->
              <a
                :href="download.affiliate_url ?? download.url"
                target="_blank"
                rel="nofollow sponsored noopener"
              >
                {{ labelPlatform(download.platform) }}
              </a>
            </li>
          </ul>
        </section>
      </div>
    </div>

    <section v-if="scriptUnits" class="media-block__section">
      <component :is="subheadTag" class="media-block__subhead">
        Scripts <span class="media-block__count">({{ scriptUnits.length }})</span>
      </component>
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
            Only scripts by {{ unit.script_creator.name }}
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
  gap: 1.5rem;
}

.media-block__head {
  display: flex;
  gap: 1.5rem;
}

.media-block__thumb {
  flex: 0 0 16rem;
  max-width: 100%;
}

.media-block__info {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.6rem;
  min-width: 0;
}

.media-block__title {
  font-size: 1.5rem;
  line-height: 1.3;
  overflow-wrap: anywhere;
}

.media-block__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  color: var(--color-muted);
  font-size: 0.875rem;
}

.media-block__by {
  font-size: 0.95rem;
}

.media-block__creator {
  color: var(--color-text);
}

.media-block__section {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}

.media-block__subhead {
  font-size: 1.1rem;
}

.media-block__count {
  color: var(--color-muted);
  font-weight: 400;
}

.media-block__downloads {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem 1rem;
}

.media-block__unit {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.35rem;
}

.media-block__scope {
  font-size: 0.8rem;
}

@media (max-width: 40rem) {
  .media-block__head {
    flex-direction: column;
  }

  .media-block__thumb {
    flex: none;
    width: 16rem;
  }
}
</style>
