<script setup lang="ts">
// 脚本创作者页：创作者摘要，加平铺他写过脚本的媒体（第 8 节）。取数和模板在 CreatorPage 里，两类创作者页共用。
// 页面按完整地址重建：换了页码就重新取数，一份地址对应一份数据
definePageMeta({ key: (route) => route.fullPath })
</script>

<template>
  <CreatorPage kind="script_creator" />
</template>
