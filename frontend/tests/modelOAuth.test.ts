import test from 'node:test'
import assert from 'node:assert/strict'
import { chatGPTModelSelection, modelAuthorizationAPI, saveChatGPT, type ModelRequest } from '../src/settings/modelOAuth.ts'

test('model authorization uses model routes and keeps callback answers in POST bodies', async () => {
 const calls: { path: string; options?: RequestInit }[] = []
 const send: ModelRequest = async <T>(path: string, options?: RequestInit) => { calls.push({ path, options }); return {} as T }
 const api = modelAuthorizationAPI(send)
 await api.start('connection', 'chatgpt')
 await api.answer('attempt', 'prompt', 'http://127.0.0.1:8083/auth/callback?code=private&state=state')
 await api.cancel('attempt')
 await api.disconnect('connection')
 assert.deepEqual(calls.map(c => c.path), ['/v1/settings/models/endpoints/connection/authorization', '/v1/settings/models/authorization/attempt/answer', '/v1/settings/models/authorization/attempt/cancel', '/v1/settings/models/endpoints/connection/disconnect'])
 assert.equal(calls[1].options?.method, 'POST')
 assert.equal(JSON.parse(String(calls[1].options?.body)).promptId, 'prompt')
 assert.ok(calls.every(c => !c.path.includes('private') && !c.path.includes('/extensions/')))
})
test('creating a ChatGPT connection sends configuration without credentials', async () => {
 let captured: unknown
 const send: ModelRequest = async <T>(_path: string, options?: RequestInit) => { captured = JSON.parse(String(options?.body)); return {} as T }
 await saveChatGPT(send, undefined, { name: 'ChatGPT' })
 assert.deepEqual(captured, { name: 'ChatGPT', authType: 'oauth', provider: 'openai-chatgpt' })
})

test('changing the default retains the service catalog rather than accumulating selection history', () => {
 const catalog = [{ slug: 'balanced', display_name: 'Balanced' }, { slug: 'fast', display_name: 'Fast' }]
 assert.deepEqual(chatGPTModelSelection('fast', catalog), ['fast', 'balanced'])
 assert.deepEqual(chatGPTModelSelection('balanced', catalog), ['balanced', 'fast'])
 // Removed catalog entries do not persist just because they were once selected.
 assert.deepEqual(chatGPTModelSelection('fast', catalog.slice(1)), ['fast'])
})
