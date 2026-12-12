<script setup lang="ts">
import type { CreatorSummary } from '~/generated/api'

// 创作者摘要：两类创作者共用这一种块，光看内容分不出是哪一类（契约里的 CreatorSummary）。
// 链到哪一类页面由用它的地方告诉它（第 8 节：指回拥有者）。heading：名字用什么标签，
// 在创作者页上是页面的 h1。
// 嵌在别的块里的时候不用这一块，用里面的两样：名字的链接和 CreatorLinks（见 CreatorLinks 的说明）
const props = defineProps<{
  creator: CreatorSummary
  kind: 'media_creator' | 'script_creator'
  heading?: 'h1' | 'h2' | 'h3'
}>()
const page = computed(() => `/${props.kind}/${props.creator.id}`)
</script>

<template>
  <div class="creator">
    <component :is="heading ?? 'h2'" class="creator__name">
      <NuxtLink :to="page">{{ creator.name }}</NuxtLink>
    </component>
    <CreatorLinks :creator="creator" />
  </div>
</template>

<style scoped>
.creator {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.creator__name a {
  color: var(--color-text);
}
</style>
