const { startFixture } = require('./controller-fixture.cjs')
startFixture({ spaceBackend: process.env.SPACES_BACKEND, spaceCard: process.env.SPACES_ID }).then(fixture => {
  console.log(fixture.origin)
  process.on('message', message => {
    if (message.type === 'stats') process.send({ type: 'stats', records: fixture.records, activeStreams: fixture.activeStreamCount })
    if (message.type === 'show') {
      fixture.durable('assistant/message', { turn: 2, step: 1, message: { id: 'live-show', blocks: [{ id: 'new-show', type: 'tool', name: 'showspace', callId: 'new-show' }] } })
      fixture.durable('tool/result', { callId: 'new-show', status: 'succeeded', space: { id: process.env.SPACES_ID } })
    }
  })
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, async () => { await fixture.close(); process.exit(0) })
})
