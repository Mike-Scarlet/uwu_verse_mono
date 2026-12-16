<script setup lang="ts">
// 「最新媒体」页（D62）：全站可见的媒体，没挂脚本的作品也有时间线。正文是 MediaFeed，type 全部。
// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
definePageMeta({ key: (route) => route.fullPath })
</script>

<template>
  <MediaFeed />
</template>
