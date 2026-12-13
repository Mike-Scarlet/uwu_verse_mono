<script setup lang="ts">
import { getMedia } from '~/generated/api'

// 媒体页（D15）：/media/{id} 是这个媒体上全部作者的脚本，/media/{id}?author=脚本创作者 id 只看他自己的。
// 接口只有一份，范围在渲染时筛。带 author 的那页 canonical 指回不带参数的。
// 页面不按完整地址重建：两种范围用的是同一份数据，换范围只是换个筛法，不用重新取
const route = useRoute()
const id = parseId(route.params.id)
if (id === null) throw createError({ statusCode: 404 })

const media = await useApi(`media:${id}`, (api) => getMedia({ client: api, path: { id }, throwOnError: true }))

// 进页面的参数在 server/middleware/canonicalize.ts 里清过，author 在的话一定是合法的 id
const authorId = computed(() => parseId(route.query.author))
// 这位作者在媒体上没有脚本（或者作者是隐藏的，D30），这一页就不存在
const units = computed(() => {
  if (authorId.value === null) return media.value.script_units
  return media.value.script_units.filter((unit) => unit.script_creator.id === authorId.value)
})
const author = computed(() => (authorId.value === null ? null : (units.value[0]?.script_creator ?? null)))
if (authorId.value !== null && units.value.length === 0) throw createError({ statusCode: 404 })

const description = computed(() => {
  const kinds = new Set(media.value.script_units.flatMap((unit) => unit.script_kinds))
  const kindsText = [...kinds].map(labelScriptKind).join(', ')
  return `Scripts for ${media.value.title}${kindsText ? `: ${kindsText}` : ''}.`
})

useHead({ link: [{ rel: 'canonical', href: `/media/${id}` }] })
useSeoMeta({
  title: () => media.value.title,
  description,
  ogTitle: () => media.value.title,
  ogDescription: description,
  ogType: () => (media.value.media_type === 'audio' ? 'music.song' : 'video.other'),
  ogImage: () => media.value.thumbnail_url ?? undefined,
})
</script>

<template>
  <MediaBlock :media="media" :script-units="units" :scoped="author !== null">
    <template #scope>
      <p v-if="author" class="media-page__scope">
        Showing only scripts by {{ author.name }}.
        <NuxtLink :to="`/media/${media.id}`">Show all scripts</NuxtLink>
      </p>
    </template>
  </MediaBlock>
</template>

<style scoped>
.media-page__scope {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem 0.75rem;
  padding: 0.6rem 0.9rem;
  border-radius: var(--radius);
  background: var(--color-accent-tint);
  color: var(--color-muted);
  font-size: 0.85rem;
}

.media-page__scope a {
  color: var(--color-accent);
  font-weight: 600;
}

.media-page__scope a:hover {
  text-decoration: underline;
}
</style>
