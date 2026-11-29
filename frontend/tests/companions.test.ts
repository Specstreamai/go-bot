import assert from 'node:assert/strict'
import { test } from 'node:test'
import { emptyTranscript, textMessage } from '../src/chat/transcript.ts'
import { companionActivity, companionId, defaultCompanion } from '../src/companions/catalog.ts'
import { translate, translateMobile } from '../src/i18n/translate.ts'

test('new message thinks until content for its active turn arrives, independent of older replies', () => {
  const state = emptyTranscript()
  state.messages.push({ ...textMessage('old', 'Earlier reply', 'assistant'), turn: 1 })
  assert.equal(companionActivity(state, true), 'thinking')
  state.activeTurn = 2
  state.messages.push({ ...textMessage('empty', '', 'assistant'), turn: 2 })
  assert.equal(companionActivity(state), 'thinking')
  state.draft = { attemptId: 'a', revision: 0, turn: 2, step: 0, startedAfterSeq: 0, nextIndex: 1, texts: { 0: 'H' } }
  assert.equal(companionActivity(state), 'working')
})

test('first content latches working through an empty retry and returns to daydreaming only when turn ends', () => {
  const state = emptyTranscript()
  state.activeTurn = 4
  assert.equal(companionActivity(state, false, true), 'working')
  state.questions.push({ callId: 'question', turn: 4, step: 1, questions: [] })
  assert.equal(companionActivity(state, false, true), 'working')
  state.activeTurn = null
  assert.equal(companionActivity(state, false, true), 'daydreaming')
})

test('completed assistant messages restore working for an active turn; a new turn starts thinking', () => {
  const state = emptyTranscript()
  state.activeTurn = 8
  state.messages.push({ ...textMessage('reply', 'Working on it', 'assistant'), turn: 8 })
  assert.equal(companionActivity(state), 'working')
  state.activeTurn = 9
  assert.equal(companionActivity(state), 'thinking')
})

test('missing and invalid saved choices use the third supplied character', () => {
  assert.equal(defaultCompanion, 'headphone-fluff')
  assert.equal(companionId(null), defaultCompanion)
  assert.equal(companionId('removed-character'), defaultCompanion)
  assert.equal(companionId('ronin-mouse'), 'ronin-mouse')
})

test('shared companion state labels retain the requested Chinese wording on every client', () => {
  for (const [key, label] of [['Original', '原型'], ['Thinking', '思考中'], ['Working', '工作中'], ['Daydreaming', '发呆中']]) {
    assert.equal(translate('zh-CN', key), label)
    assert.equal(translateMobile('zh-CN', key), label)
  }
})
