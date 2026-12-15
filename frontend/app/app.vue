<script setup lang="ts">
// 站点外壳：页头加页面。搜索框在页头里（SiteHeader，D19）。
// 错误页（error.vue）不走这里，它替换掉整个应用（外壳那几样它自己带一份）
useHead({
  htmlAttrs: { lang: 'en' },
  titleTemplate: (title?: string) => (title ? `${title} · uwuverse` : 'uwuverse'),
})
</script>

<template>
  <div class="site">
    <a class="skip-link" href="#main">Skip to content</a>
    <SiteHeader />
    <main id="main" class="site-main">
      <div class="container">
        <NuxtPage />
      </div>
    </main>
    <SiteFooter />
  </div>
</template>
