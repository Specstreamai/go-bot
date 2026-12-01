// Deterministic lifecycle controls for native companion UI verification.
// No Host or model is started. A separate process keeps ADB from blocking SSE.
const { startNavigationFixture } = require('../../desktop/scripts/navigation-fixture.cjs')
startNavigationFixture().then(fixture => {
  console.log(fixture.origin)
  let turn = 2, seq = 4, attempt = 'companion-2'
  const durable = (type, data) => { seq++; fixture.durable(type, data) }
  process.on('message', message => {
    if (message.type === 'start') {
      turn++
      attempt = 'companion-' + turn
      durable('user/message', { id: 'user-' + turn, blocks: [{ id: 'user-' + turn + '/0', type: 'text', text: 'Help me plan my day.' }] })
      durable('turn/start', { turn })
      fixture.emit('assistant-stream', { frame: { type: 'start', attemptId: attempt, revision: 1, turn, step: 1, startedAfterSeq: seq } })
    } else if (message.type === 'first') {
      fixture.emit('assistant-stream', { frame: { type: 'chunk', attemptId: attempt, revision: 1, index: 0, chunk: { type: 'text-delta', text: 'I will put together a short plan.' } } })
    } else if (message.type === 'retry') {
      fixture.emit('assistant-stream', { frame: { type: 'start', attemptId: attempt + '-retry', revision: 2, turn, step: 1, startedAfterSeq: seq } })
    } else if (message.type === 'finish') {
      durable('assistant/message', { turn, step: 1, message: { id: 'answer-' + turn, blocks: [{ id: 'answer-' + turn + '/0', type: 'text', text: 'Your plan is ready.' }] } })
      durable('turn/end', { turn })
    } else if (message.type === 'ordinary') {
      for (const [type, data] of [
        ['turn/start', { turn: 1 }],
        ['assistant/message', { turn: 1, step: 1, message: { id: 'ordinary-answer', blocks: [{ id: 'ordinary-text', type: 'text', text: 'Ordinary chat is working.' }] } }],
      ]) fixture.emit('session', { seq: ++seq, type, data }, fixture.ordinaryId)
    }
    process.send({ type: 'done', request: message.type, records: fixture.records })
  })
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, async () => { await fixture.close(); process.exit(0) })
})
