<script setup lang="ts">
// 站点外壳：页头加页面。首页的搜索框到第 6 步和搜索结果页一起加（D19）。
// 错误页（error.vue）不走这里，它替换掉整个应用
useHead({
  htmlAttrs: { lang: 'en' },
  titleTemplate: (title?: string) => (title ? `${title} · uwuverse` : 'uwuverse'),
})
</script>

<template>
  <div class="site">
    <header class="site-header">
      <NuxtLink to="/" class="site-header__home">uwuverse</NuxtLink>
    </header>
    <main class="site-main">
      <NuxtPage />
    </main>
  </div>
</template>
