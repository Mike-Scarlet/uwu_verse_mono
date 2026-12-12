// 探活：只证明这个进程在应答。不探后端——页面有缓存（D13）的时候，后端短暂连不上页面照常发得出去，
// 探后端反而会把前端判成不健康。
// Playwright 起开发服务器时也靠它等就绪（playwright.config.ts）：首页要等后端，这页不用
export default defineEventHandler(() => ({ status: 'ok' }))
