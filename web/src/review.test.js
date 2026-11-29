import { test } from 'node:test'
import assert from 'node:assert/strict'
import { groupBySection, batchOutcome } from './review.js'

const item = (id, kind, section, checked = false) => ({ id, kind, section, checked })

test('pending items are grouped under their section, in queue order', () => {
  const groups = groupBySection([
    item('1', 'pair', 'Link suggestions (2026-08-19 00:11)'),
    item('2', 'pair', 'Link suggestions (2026-08-19 00:11)'),
    item('3', 'resurface', 'Resurfaced connections (2026-10-12 06:38)'),
    item('4', 'pair', 'Link suggestions (2026-08-20 00:59)'),
    item('5', 'pair', 'Link suggestions (2026-08-19 00:11)'),
  ])
  assert.deepEqual(groups.map((g) => g.section), [
    'Link suggestions (2026-08-19 00:11)',
    'Resurfaced connections (2026-10-12 06:38)',
    'Link suggestions (2026-08-20 00:59)',
  ])
  assert.deepEqual(groups[0].items.map((i) => i.id), ['1', '2', '5'])
})

test('only link suggestions count towards a batch', () => {
  const [links, mixed, other] = groupBySection([
    item('1', 'pair', 'A'), item('2', 'link', 'A'), item('3', 'pair', 'A'),
    item('4', 'pair', 'B'), item('5', 'triage', 'B'), item('6', 'info', 'B'),
    item('7', 'triage', 'C'), item('8', 'merge', 'C'),
  ])
  assert.equal(links.batchable, 3)
  assert.equal(mixed.batchable, 1)
  assert.equal(other.batchable, 0)
})

test('resolved items never appear in a group', () => {
  const groups = groupBySection([item('1', 'pair', 'A', true), item('2', 'pair', 'A')])
  assert.equal(groups.length, 1)
  assert.deepEqual(groups[0].items.map((i) => i.id), ['2'])
  assert.equal(groups[0].batchable, 1)
})

test('items with no section share one unnamed group', () => {
  const groups = groupBySection([item('1', 'info', ''), item('2', 'info', undefined)])
  assert.equal(groups.length, 1)
  assert.equal(groups[0].items.length, 2)
})

test('the outcome message says what happened, including what was left', () => {
  assert.deepEqual(batchOutcome({ accepted: 10, failed: [] }),
    { level: 'ok', text: 'Applied 10 links to the vault.' })
  assert.deepEqual(batchOutcome({ accepted: 1, failed: [] }),
    { level: 'ok', text: 'Applied 1 link to the vault.' })
  const partial = batchOutcome({ accepted: 9, failed: [{ line: '- [ ] [[a]] ↔ [[b]]', error: 'accept target note: not found' }] })
  assert.equal(partial.level, 'error')
  assert.match(partial.text, /Applied 9 links/)
  assert.match(partial.text, /1 could not be applied and is still in the queue/)
  assert.match(partial.text, /not found/)
  const none = batchOutcome({ accepted: 0, failed: [{ error: 'x' }, { error: 'y' }] })
  assert.equal(none.level, 'error')
  assert.match(none.text, /2 could not be applied and are still in the queue/)
})
