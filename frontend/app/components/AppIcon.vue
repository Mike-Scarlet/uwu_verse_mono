<script setup lang="ts">
// 内联线性图标（第 5 步不引图标库）：lucide 风格的 24×24 描边路径，全部用 <path> 表达
// （圆也拆成两段圆弧），fill:none、currentColor，大小随调用处给。名字不存在时画个空壳不报错。
const icons: Record<string, string[]> = {
  search: ['M4.5 11a6.5 6.5 0 1 0 13 0a6.5 6.5 0 1 0-13 0', 'm16 16 4.5 4.5'],
  external: [
    'M15 4h5v5',
    'M20 4l-9 9',
    'M18 13.5V19a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5.5',
  ],
  'arrow-right': ['M4 12h15', 'm13 6 6 6-6 6'],
  'arrow-left': ['M20 12H5', 'm11 6-6 6 6 6'],
  calendar: [
    'M4 6.5A1.5 1.5 0 0 1 5.5 5h13A1.5 1.5 0 0 1 20 6.5V19a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19Z',
    'M8 3v4',
    'M16 3v4',
    'M4 10.5h16',
  ],
  film: [
    'M4 5.5A1.5 1.5 0 0 1 5.5 4h13A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18.5Z',
    'M8 4v16',
    'M16 4v16',
  ],
  music: [
    'M9 17.5V5.5l11-2v12',
    'M3.5 17.5a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0',
    'M15.5 15.5a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0',
  ],
  user: [
    'M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8',
    'M5 20.5c0.5-4 3.2-6.5 7-6.5s6.5 2.5 7 6.5',
  ],
  users: [
    'M13 7a4 4 0 1 0-8 0a4 4 0 1 0 8 0',
    'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2',
    'M22 21v-2a4 4 0 0 0-3-3.87',
    'M16 3.13a4 4 0 0 1 0 7.75',
  ],
  pen: ['M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z'],
  globe: [
    'M3 12a9 9 0 1 0 18 0a9 9 0 1 0-18 0',
    'M3.5 12h17',
    'M12 3c2.4 2.5 3.8 5.6 3.8 9s-1.4 6.5-3.8 9c-2.4-2.5-3.8-5.6-3.8-9S9.6 5.5 12 3Z',
  ],
  image: [
    'M3.5 6.5A1.5 1.5 0 0 1 5 5h14a1.5 1.5 0 0 1 1.5 1.5v11A1.5 1.5 0 0 1 19 19H5a1.5 1.5 0 0 1-1.5-1.5Z',
    'M7 10.2a1.4 1.4 0 1 0 2.8 0a1.4 1.4 0 1 0-2.8 0',
    'm5.5 16.5 3.5-3.5 3 3 3.5-3.5 3 3',
  ],
  download: ['M12 4v11', 'm7.5 10.5 4.5 4.5 4.5-4.5', 'M5 20h14'],
  tag: ['M3.5 3.5H11l9.5 9.5-7.5 7.5L3.5 11Z', 'M6.8 6.8a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0'],
  sparkle: [
    'M12 4C12.9 8.2 15.8 11.1 20 12C15.8 12.9 12.9 15.8 12 20C11.1 15.8 8.2 12.9 4 12C8.2 11.1 11.1 8.2 12 4Z',
  ],
  play: ['M7.5 5.5v13L18.5 12Z'],
}

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 16 })
const paths = computed(() => icons[props.name] ?? [])
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="2"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
    class="app-icon"
  >
    <path v-for="(d, i) of paths" :key="i" :d="d" />
  </svg>
</template>

<style scoped>
.app-icon {
  flex: none;
}
</style>
