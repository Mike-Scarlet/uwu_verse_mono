<script setup lang="ts">
import type { NuxtError } from '#app'

// 错误页。接口取不到数时页面按 D46 的业务码翻成状态码（app/utils/apiError.ts）：
// 记录不存在、页码翻出范围是 404；Go 出错是 502，Go 没应答是 503。
// 4xx、5xx 不进页面缓存，所以这页每次都是现渲染的
const props = defineProps<{ error: NuxtError }>()

const texts: Record<number, { title: string; message: string }> = {
  404: {
    title: 'Page not found',
    message: 'This page does not exist, or it is not available anymore.',
  },
  502: {
    title: 'Something went wrong',
    message: 'The site hit an unexpected error. Please try again in a moment.',
  },
  503: {
    title: 'Temporarily unavailable',
    message: 'The site is temporarily unavailable. Please try again in a moment.',
  },
}

// 默认给 500 用的
const fallback = { title: 'Something went wrong', message: 'The site hit an unexpected error. Please try again in a moment.' }
const text = computed(() => texts[props.error.statusCode ?? 500] ?? fallback)

// 这页替换掉 app.vue，所以标题模板和页头要自己带一份
useHead({ titleTemplate: () => `${text.value.title} · uwuverse` })
</script>

<template>
  <div class="site">
    <header class="site-header">
      <NuxtLink to="/" class="site-header__home">uwuverse</NuxtLink>
    </header>
    <main class="site-main error-page">
      <p class="error-page__code">{{ error.statusCode }}</p>
      <h1 class="error-page__title">{{ text.title }}</h1>
      <p class="error-page__message">{{ text.message }}</p>
      <NuxtLink to="/" class="error-page__home">Back to the home page</NuxtLink>
    </main>
  </div>
</template>

<style scoped>
.error-page {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.75rem;
}

.error-page__code {
  color: var(--color-muted);
  font-size: 0.875rem;
}

.error-page__title {
  font-size: 1.5rem;
}

.error-page__home {
  margin-top: 0.5rem;
  padding: 0.4rem 0.9rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}
</style>
