// Pure logic for the Review tab: grouping the queue into its sections and
// wording the result of a batch accept. No React, no fetch — testable with
// `npm test`.

// The kinds one click may accept in bulk. Keep in step with batchKinds in
// internal/review/review.go: the server refuses anything else, so a kind added
// here alone would offer a button that fails.
export const BATCH_KINDS = ['link', 'pair']

// groupBySection groups pending items under their queue section heading, in
// the order sections first appear. `batchable` is how many of a group's items
// a batch accept would take.
export function groupBySection(items) {
  const groups = []
  const bySection = new Map()
  for (const it of items || []) {
    if (it.checked) continue
    const section = it.section || ''
    let g = bySection.get(section)
    if (!g) {
      g = { section, items: [], batchable: 0 }
      bySection.set(section, g)
      groups.push(g)
    }
    g.items.push(it)
    if (BATCH_KINDS.includes(it.kind)) g.batchable += 1
  }
  return groups
}

// batchOutcome turns the server's {accepted, failed} into a toast: plain when
// everything applied, an error (with the first reason) when some did not — a
// partial batch is not a success to wave through.
export function batchOutcome(res) {
  const accepted = res?.accepted || 0
  const failed = res?.failed || []
  const applied = `Applied ${accepted} link${accepted === 1 ? '' : 's'} to the vault.`
  if (failed.length === 0) return { level: 'ok', text: applied }
  const left = failed.length === 1
    ? '1 could not be applied and is still in the queue'
    : `${failed.length} could not be applied and are still in the queue`
  const why = failed[0]?.error ? ` (${failed[0].error})` : ''
  return { level: 'error', text: `${applied} ${left}${why}.` }
}
