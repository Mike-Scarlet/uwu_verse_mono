<script setup lang="ts">
import type { CreatorSummary } from '~/generated/api'

// 创作者摘要：两类创作者共用这一种块，光看内容分不出是哪一类（契约里的 CreatorSummary）。
// 链到哪一类页面由用它的地方告诉它（第 8 节：指回拥有者）。heading：名字用什么标签，
// 在创作者页上是页面的 h1。showLinks：出不出站外链接（默认出）；搜索结果里不出，
// 名字链去站内页就够了，站外主页在创作者页上还有（2026-12-15 站长定的）。
// 嵌在别的块里的时候不用这一块，用里面的两样：名字的链接和 CreatorLinks（见 CreatorLinks 的说明）
// showLinks 要配 true 的默认值：纯 Boolean 的 prop 不传时会被 Vue 铸成 false，光判 undefined
// 或 !== false 都挡不住（2026-12-15 实测创作者页的链接因此整个消失），有默认值才走默认值
const props = withDefaults(
  defineProps<{
    creator: CreatorSummary
    kind: 'media_creator' | 'script_creator'
    heading?: 'h1' | 'h2' | 'h3'
    showLinks?: boolean
  }>(),
  { showLinks: true },
)
const page = computed(() => `/${props.kind}/${props.creator.id}`)
const role = computed(() => (props.kind === 'media_creator' ? 'Media creator' : 'Script creator'))
// 头像没有这个字段，先拿名字首字母顶上（同一份数据人人看到的一样，SSR 不会对不上）
const monogram = computed(() => props.creator.name.charAt(0).toUpperCase())
</script>

<template>
  <div class="creator">
    <span class="creator__avatar" aria-hidden="true">{{ monogram }}</span>
    <div class="creator__id">
      <p class="creator__role">{{ role }}</p>
      <component :is="heading ?? 'h2'" class="creator__name">
        <NuxtLink :to="page">{{ creator.name }}</NuxtLink>
      </component>
    </div>
    <CreatorLinks v-if="showLinks" :creator="creator" />
  </div>
</template>

<style scoped>
.creator {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.9rem 1.25rem;
  min-width: 0;
}

.creator__avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 3.25rem;
  height: 3.25rem;
  border-radius: var(--radius-pill);
  background: var(--brand-gradient);
  box-shadow: var(--shadow-sm);
  color: #fff;
  font-size: 1.35rem;
  font-weight: 800;
}

.creator__id {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.creator__role {
  color: var(--color-muted);
  font-size: 0.7rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.07em;
}

.creator__name {
  overflow-wrap: anywhere;
  font-size: clamp(1.4rem, 1.2rem + 1vw, 1.8rem);
  font-weight: 800;
  letter-spacing: -0.02em;
}

.creator__name a {
  color: var(--color-text);
}

.creator__name a:hover {
  color: var(--color-accent);
}
</style>
