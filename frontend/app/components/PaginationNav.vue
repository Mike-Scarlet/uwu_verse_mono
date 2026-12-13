<script setup lang="ts">
// 翻页（D52）：页码从 1 起，每页条数由服务端定。页码、上一页和下一页都是真的链接，搜索引擎走得通。
// 第 1 页的规范地址不带 page 参数。页码条按「首页 + 当前页前后一页 + 末页」出，中间跳开的地方给省略号。
const props = defineProps<{ page: number; totalPages: number }>()

type PageItem = { type: 'page'; n: number } | { type: 'gap' }

const items = computed<PageItem[]>(() => {
  const picked = new Set<number>([1, props.totalPages])
  for (let n = props.page - 1; n <= props.page + 1; n++) {
    if (n >= 1 && n <= props.totalPages) picked.add(n)
  }
  const items: PageItem[] = []
  let prev = 0
  for (const n of [...picked].sort((a, b) => a - b)) {
    if (n - prev > 1) items.push({ type: 'gap' })
    items.push({ type: 'page', n })
    prev = n
  }
  return items
})

const route = useRoute()

function toPage(target: number): string | { path: string; query: { page: number } } {
  return target > 1 ? { path: route.path, query: { page: target } } : route.path
}
</script>

<template>
  <nav v-if="props.totalPages > 1" class="pagination" aria-label="Pagination">
    <NuxtLink v-if="props.page > 1" :to="toPage(props.page - 1)" class="pagination__nav" rel="prev">
      <AppIcon name="arrow-left" :size="14" />
      <span>Previous</span>
    </NuxtLink>
    <ul class="pagination__pages">
      <template v-for="(item, i) in items" :key="i">
        <li v-if="item.type === 'gap'" class="pagination__gap" aria-hidden="true">…</li>
        <li v-else>
          <span v-if="item.n === props.page" class="pagination__current" aria-current="page">{{ item.n }}</span>
          <NuxtLink v-else :to="toPage(item.n)" class="pagination__page">{{ item.n }}</NuxtLink>
        </li>
      </template>
    </ul>
    <NuxtLink v-if="props.page < props.totalPages" :to="toPage(props.page + 1)" class="pagination__nav" rel="next">
      <span>Next</span>
      <AppIcon name="arrow-right" :size="14" />
    </NuxtLink>
    <span class="pagination__status">Page {{ props.page }} of {{ props.totalPages }}</span>
  </nav>
</template>

<style scoped>
.pagination {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 0.75rem;
  margin-top: 1.75rem;
}

.pagination__nav {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.35rem 0.8rem;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 0.83rem;
  font-weight: 600;
  transition:
    border-color 0.15s var(--ease),
    color 0.15s var(--ease);
}

.pagination__nav:hover {
  border-color: var(--color-accent);
  color: var(--color-accent);
}

.pagination__pages {
  display: flex;
  align-items: center;
  gap: 0.3rem;
}

.pagination__page {
  display: grid;
  place-items: center;
  min-width: 2rem;
  height: 2rem;
  padding: 0 0.35rem;
  border: 1px solid var(--color-border);
  border-radius: 9px;
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 0.83rem;
  font-weight: 600;
  transition:
    border-color 0.15s var(--ease),
    color 0.15s var(--ease);
}

.pagination__page:hover {
  border-color: var(--color-accent);
  color: var(--color-accent);
}

.pagination__current {
  display: grid;
  place-items: center;
  min-width: 2rem;
  height: 2rem;
  padding: 0 0.35rem;
  border-radius: 9px;
  background: linear-gradient(135deg, var(--color-accent), var(--color-accent-2));
  color: #fff;
  font-size: 0.83rem;
  font-weight: 700;
}

.pagination__gap {
  padding: 0 0.15rem;
  color: var(--color-muted);
}

.pagination__status {
  margin-left: auto;
  color: var(--color-muted);
  font-size: 0.8rem;
}

@media (max-width: 34rem) {
  .pagination__status {
    display: none;
  }
}
</style>
