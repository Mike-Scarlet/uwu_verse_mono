// @ts-check
import withNuxt from './.nuxt/eslint.config.mjs'

export default withNuxt(
  // 生成物不手改，也不 lint（AGENTS.md）。Playwright 跑出来的产物同样不看
  { ignores: ['app/generated/**', 'test-results/**', 'playwright-report/**'] },

  {
    files: ['app/**/*.vue', 'app/**/*.ts', 'shared/**/*.ts'],
    rules: {
      // D37、AGENTS.md：个人数据不进服务端渲染的页面。个人状态只从浏览器侧补取，
      // 组件里不许直接请求 /me 开头的地址。生成客户端里没有 /me 的接口，所以字面量出现就是手写的
      'no-restricted-syntax': [
        'error',
        {
          selector: "Literal[value=/^\\/(api\\/)?me(\\/|$)/]",
          message: '不许在组件里直接请求 /me 开头的地址：个人数据不进服务端渲染的页面（D13）。',
        },
        {
          selector: 'TemplateLiteral > TemplateElement[value.raw=/^\\/(api\\/)?me(\\/|$)/]',
          message: '不许在组件里直接请求 /me 开头的地址：个人数据不进服务端渲染的页面（D13）。',
        },
      ],
    },
  },
)
