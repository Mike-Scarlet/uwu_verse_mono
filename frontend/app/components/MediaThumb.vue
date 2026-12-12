<script setup lang="ts">
// 缩略图的盒子（docs/image-host.md 第 3 节第 8 条）：普通 <img>、懒加载、固定宽高比的盒子。
// 盒子定死宽高比，接口不用返回宽高，页面也不会跳。缺缩略图（地址是 null）、图没加载出来
// （图床没起、key 取不到）都显示占位
const props = defineProps<{ src: string | null }>()
const broken = ref(false)
// 同一个盒子换了一张图，加载失败的记号要清掉
watch(
  () => props.src,
  () => {
    broken.value = false
  },
)
</script>

<template>
  <div class="thumb">
    <img
      v-if="src && !broken"
      :src="src"
      alt=""
      loading="lazy"
      decoding="async"
      class="thumb__img"
      @error="broken = true"
    >
    <span v-else class="thumb__placeholder">No thumbnail</span>
  </div>
</template>

<style scoped>
.thumb {
  overflow: hidden;
  aspect-ratio: 4 / 3;
  border-radius: var(--radius);
  background: var(--color-surface-muted);
}

.thumb__img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.thumb__placeholder {
  display: grid;
  place-items: center;
  height: 100%;
  color: var(--color-muted);
  font-size: 0.75rem;
}
</style>
