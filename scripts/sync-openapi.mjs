import { readFile, writeFile, readdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'

// 契约以 docs/ 为权威，后端通过 go:embed 使用副本。这里统一同步两处：
// OpenAPI 文档与 Candidate / QualityReport JSON Schema，并让 --check 拦截漂移。
const root = fileURLToPath(new URL('..', import.meta.url))
const check = process.argv.includes('--check')

const pairs = [['docs/openapi.json', 'backend/internal/transport/httpapi/openapi.json']]
const schemaDir = join(root, 'docs/schemas')
const schemaNames = (await readdir(schemaDir)).filter(name => name.endsWith('.json')).sort()
for (const name of schemaNames) {
  pairs.push([`docs/schemas/${name}`, `backend/internal/quiz/contract/schemas/${name}`])
}

const stale = []
for (const [source, target] of pairs) {
  const data = await readFile(join(root, source))
  JSON.parse(data.toString()) // 语法错误立即失败，不写入损坏副本
  if (!check) {
    await writeFile(join(root, target), data)
    continue
  }
  const current = await readFile(join(root, target)).catch(() => null)
  if (current === null || !current.equals(data)) stale.push(target)
}

if (check) {
  if (stale.length > 0) throw new Error(`契约嵌入副本过期：${stale.join('、')}；请运行 npm run api:sync`)
  console.log(`契约副本一致（${pairs.length} 个文件）`)
} else {
  console.log(`契约已同步（${pairs.length} 个文件）`)
}
