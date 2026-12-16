<script setup lang="ts">
// 页头：站名回首页，吸顶加毛玻璃，右边是搜索框（D19）。搜索框只有这一个，所有页面同一个位置
// （站长 2026-12-15 定：首页正文不另放大框）——页眉吸顶，结果页滚到底它也在眼前。
// 提交才搜，不做输入即搜。在 /search 上输入框跟着地址里的 q 走：带着当前词，改词回车就是重新搜；
// 离开这页清空。导航起了一个口（Media 通到「最新媒体」页，D62），等页面再多再扩。
const route = useRoute()

// 进页面的参数在 server/middleware/canonicalize.ts 里清过，q 在的话一定是去过首尾空白的字符串
const currentQuery = () => (typeof route.query.q === 'string' ? route.query.q : '')
const query = ref(currentQuery())
watch(
  () => route.query.q,
  () => {
    query.value = currentQuery()
  },
)

function submit() {
  // 空的不搜：契约里 q 是必填的
  const q = query.value.trim()
  if (q !== '') navigateTo({ path: '/search', query: { q } })
}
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
      <!-- 导航先起一个口：Media 通到「最新媒体」页（D62），没挂脚本的作品从这里进。
           等页面再多，跟着扩成一组 -->
      <nav class="site-header__nav" aria-label="Site">
        <NuxtLink to="/media" class="site-header__nav-link">Media</NuxtLink>
      </nav>
      <!-- action 和 method 是接管之前的兜底：页面刚到、还没水合完就回车，走的是浏览器原生提交，
           没有它们词就丢在当前页的地址上了 -->
      <form role="search" action="/search" method="get" class="site-header__search" @submit.prevent="submit">
        <button type="submit" class="site-header__submit" aria-label="Search">
          <AppIcon name="search" :size="14" />
        </button>
        <input
          v-model="query"
          type="search"
          name="q"
          class="site-header__input"
          placeholder="Search"
          aria-label="Search by title, product code or creator name"
          maxlength="100"
        >
      </form>
    </div>
  </header>
</template>
