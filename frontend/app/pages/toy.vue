<script setup lang="ts">
// D38 的玩具页：输出渲染时刻，观察缓存什么时候更新。验完可删。
const renderedAt = new Date().toISOString()
</script>

<template>
  <div>toy, rendered at {{ renderedAt }}</div>
</template>
