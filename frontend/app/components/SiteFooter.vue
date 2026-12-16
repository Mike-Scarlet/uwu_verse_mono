<script setup lang="ts">
// 页脚：品牌一句话加站内入口。链接随页面增多再补，这里先只放现在真实存在的。
</script>

<template>
  <footer class="site-footer">
    <div class="container site-footer__wrap">
      <div class="site-footer__grid">
        <div>
          <p class="site-footer__name">uwuverse</p>
          <p class="site-footer__tagline">Funscript and Vorze scripts, with the media they are made for.</p>
        </div>
        <nav class="site-footer__nav" aria-label="Footer">
          <p class="site-footer__head">Browse</p>
          <ul>
            <li><NuxtLink to="/">Latest scripts</NuxtLink></li>
            <li><NuxtLink to="/media">Latest media</NuxtLink></li>
          </ul>
        </nav>
      </div>
      <p class="site-footer__legal">© 2026 uwuverse</p>
    </div>
  </footer>
</template>
