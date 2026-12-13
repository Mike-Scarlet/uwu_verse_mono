<script setup lang="ts">
import { getMedia, getScriptUnit } from '~/generated/api'

// 脚本单元页（第 8 节）：脚本单元块带着媒体卡片。下载方式不在脚本单元块里，再问一次媒体（D51）；
// key 和媒体页是同一个，从那边点过来就直接用已有的结果
const route = useRoute()
const id = parseId(route.params.id)
if (id === null) throw createError({ statusCode: 404 })

const unit = await useApi(`script-unit:${id}`, (api) =>
  getScriptUnit({ client: api, path: { id }, throwOnError: true }),
)
const media = await useApi(`media:${unit.value.media.id}`, (api) =>
  getMedia({ client: api, path: { id: unit.value.media.id }, throwOnError: true }),
)

const title = computed(() => `Scripts for ${unit.value.media.title} by ${unit.value.script_creator.name}`)

useSeoMeta({
  title,
  description: title,
  ogTitle: title,
  ogImage: () => media.value.thumbnail_url ?? undefined,
})
</script>

<template>
  <div class="script-page">
    <h1 class="page-title">Scripts for {{ unit.media.title }}</h1>
    <ScriptUnitBlock :unit="unit" show-media heading="h2" />
    <MediaBlock :media="media" heading="h2" />
  </div>
</template>

<style scoped>
.script-page {
  display: grid;
  gap: 1.75rem;
}
</style>
