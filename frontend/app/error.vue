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

// 这页替换掉 app.vue，所以标题模板和页头页脚要自己带一份
useHead({ titleTemplate: () => `${text.value.title} · uwuverse` })
</script>

<template>
  <div class="site">
    <SiteHeader />
    <main class="site-main">
      <div class="container">
        <div class="error-page">
          <p class="error-page__code" aria-hidden="true">{{ error.statusCode }}</p>
          <h1 class="error-page__title">{{ text.title }}</h1>
          <p class="error-page__message">{{ text.message }}</p>
          <NuxtLink to="/" class="btn btn--primary error-page__home">
            <AppIcon name="arrow-left" :size="15" />
            <span>Back to the home page</span>
          </NuxtLink>
        </div>
      </div>
    </main>
    <SiteFooter />
  </div>
</template>

<style scoped>
.error-page {
  display: flex;
  flex-direction: column;
  align-items: center;
  max-width: 34rem;
  margin: 3rem auto 0;
  padding: 2.5rem 2rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-sm);
  text-align: center;
}

.error-page__code {
  font-size: 3.5rem;
  font-weight: 800;
  letter-spacing: -0.04em;
  line-height: 1;
  background: linear-gradient(135deg, var(--color-accent), var(--color-accent-2));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.error-page__title {
  margin-top: 0.9rem;
  font-size: 1.5rem;
  font-weight: 800;
}

.error-page__message {
  margin-top: 0.5rem;
  color: var(--color-muted);
}

.error-page__home {
  margin-top: 1.4rem;
}
</style>
