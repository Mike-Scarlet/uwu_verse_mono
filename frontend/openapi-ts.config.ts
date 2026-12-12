// 前端的类型化客户端从契约生成（D2）。入口是仓库根目录的 bash scripts/gen-api.sh，
// 契约改完两边一起重新生成。生成物在 app/generated/api/，不手改。
import { defineConfig } from '@hey-api/openapi-ts'

export default defineConfig({
  input: '../openapi/openapi.yaml',
  output: 'app/generated/api',
})
