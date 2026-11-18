// 任务 1.3 隔离回归用的课程网关替身：只实现 /embeddings 与 /chat/completions。
// 不包含真实密钥、真实模型或课程材料；输出为固定合成文本。
import http from 'node:http'

const port = Number(process.env.GATEWAY_PORT ?? 8082)
const streamDelay = Number(process.env.GATEWAY_STREAM_DELAY_MS ?? 5)
const streamChunk = Number(process.env.GATEWAY_STREAM_CHUNK ?? 8)
const embedDelay = Number(process.env.GATEWAY_EMBED_DELAY_MS ?? 0)
const log = (event, fields = {}) => console.log(JSON.stringify({ event, ...fields }))
let available = true

const server = http.createServer(async (request, response) => {
  // 只供本机浏览器验收控制依赖可达性；不模拟真实模型输出。
  const remote = request.socket.remoteAddress ?? ''
  if (request.url === '/__control/down' || request.url === '/__control/up') {
    if (!['127.0.0.1', '::1', '::ffff:127.0.0.1'].includes(remote)) {
      response.writeHead(403, { 'Content-Type': 'application/json' })
      response.end(JSON.stringify({ error: 'control endpoint is loopback only' }))
      return
    }
    available = request.url.endsWith('/up')
    log('control', { available })
    response.writeHead(200, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ available }))
    return
  }
  if (request.method !== 'POST') {
    response.writeHead(405, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ error: 'method not allowed' }))
    return
  }
  if (!available) {
    log('unavailable', { path: request.url })
    response.writeHead(503, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ error: 'temporary unavailable' }))
    return
  }
  let raw = ''
  for await (const chunk of request) raw += chunk
  let body = {}
  try { body = JSON.parse(raw) } catch { /* 由端点各自校验 */ }

  if (request.url === '/embeddings') {
    const inputs = Array.isArray(body.input) ? body.input : [String(body.input ?? '')]
    if (embedDelay > 0) {
      log('embed_slow', { count: inputs.length, delay_ms: embedDelay })
      await new Promise(resolve => setTimeout(resolve, embedDelay))
    }
    const data = inputs.map((text, index) => {
      const value = Array.from(String(text))
      return {
        object: 'embedding',
        index,
        // 4 维确定性向量：非零、有限，足以验证维度与回表链路。
        embedding: [1, (value.length % 7) + 1, (value[0]?.codePointAt(0) ?? 1) % 11 + 1, (value.length % 3) + 1],
      }
    })
    log('embeddings', { count: inputs.length })
    response.writeHead(200, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ object: 'list', data, model: body.model ?? 'verify-embedding' }))
    return
  }

  if (request.url === '/chat/completions') {
    const messages = Array.isArray(body.messages) ? body.messages : []
    const lastUser = [...messages].reverse().find(message => message.role === 'user')?.content ?? ''
    const answer = `根据本班材料，课程考核方式为平时 40%、期末 60% [1]。合成回答，问题长度 ${Array.from(String(lastUser)).length}。`
    if (body.stream) {
      log('chat_stream', { messages: messages.length })
      response.writeHead(200, { 'Content-Type': 'text/event-stream; charset=utf-8', 'Cache-Control': 'no-store' })
      const pieces = Array.from(answer)
      for (let index = 0; index < pieces.length; index += streamChunk) {
        const delta = pieces.slice(index, index + streamChunk).join('')
        response.write(`data: ${JSON.stringify({ choices: [{ delta: { content: delta }, index: 0 }] })}\n\n`)
        await new Promise(resolve => setTimeout(resolve, streamDelay))
      }
      response.write('data: [DONE]\n\n')
      response.end()
      return
    }
    log('chat', { messages: messages.length })
    response.writeHead(200, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content: answer }, index: 0 }] }))
    return
  }

  response.writeHead(404, { 'Content-Type': 'application/json' })
  response.end(JSON.stringify({ error: 'not found' }))
})

server.listen(port, '0.0.0.0', () => log('gateway_stub_started', { port }))
