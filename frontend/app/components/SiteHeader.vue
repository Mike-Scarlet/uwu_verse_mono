<script setup lang="ts">
// 页头：站名回首页，吸顶加毛玻璃。搜索框到第 6 步和搜索结果页一起加（D19），
// 现在先放「soon」占位，说明入口在路上、点了没反应不是坏了。导航等页面多了一起补。
</script>

<template>
  <header class="site-header">
    <div class="container site-header__inner">
      <NuxtLink to="/" class="site-header__home">
        <span class="site-header__mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <path
              d="M12 4C12.9 8.2 15.8 11.1 20 12C15.8 12.9 12.9 15.8 12 20C11.1 15.8 8.2 12.9 4 12C8.2 11.1 11.1 8.2 12 4Z"
              fill="#fff"
            />
          </svg>
        </span>
        <span class="site-header__wordmark">uwuverse</span>
      </NuxtLink>
      <div class="site-header__search" aria-hidden="true">
        <AppIcon name="search" :size="14" />
        <span>Search</span>
        <span class="site-header__soon">soon</span>
      </div>
    </div>
  </header>
</template>
