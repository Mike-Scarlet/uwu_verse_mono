<script setup lang="ts">
// 「最新媒体」页的视频一档（D62）。静态路由稳压过 media/[id] 的动态段，/media/video 到不了详情页。
// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
definePageMeta({ key: (route) => route.fullPath })
</script>

<template>
  <MediaFeed type="video" />
</template>
