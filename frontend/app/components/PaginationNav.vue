<script setup lang="ts">
// 翻页（D52）：页码从 1 起，每页条数由服务端定。上一页和下一页是真的链接，搜索引擎走得通。
// 第 1 页的规范地址不带 page 参数
defineProps<{ page: number; totalPages: number }>()
const route = useRoute()

function toPage(target: number): string | { path: string; query: { page: number } } {
  return target > 1 ? { path: route.path, query: { page: target } } : route.path
}
</script>

<template>
  <nav v-if="totalPages > 1" class="pagination" aria-label="Pagination">
    <NuxtLink v-if="page > 1" :to="toPage(page - 1)" class="pagination__link" rel="prev">Previous</NuxtLink>
    <span class="pagination__status">Page {{ page }} of {{ totalPages }}</span>
    <NuxtLink v-if="page < totalPages" :to="toPage(page + 1)" class="pagination__link" rel="next">Next</NuxtLink>
  </nav>
</template>

<style scoped>
.pagination {
  display: flex;
  align-items: center;
  gap: 1rem;
  margin-top: 1.5rem;
}

.pagination__link {
  padding: 0.3rem 0.8rem;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.pagination__status {
  color: var(--color-muted);
  font-size: 0.875rem;
}
</style>
