# docs/internal/superpowers — design specs of record

`specs/` holds the per-slice design documents written during the build cycles
(2026-07-02 onwards). **They are load-bearing**: ADRs in
`docs/internal/02-architecture.md` cite them as the design of record — do not
delete or renumber them.

`plans/` holds the step-by-step execution plans for the slices built on
2026-08-20 and 2026-08-21. Every plan there was executed to completion; the
spec in `specs/` plus the code are what describe the result. The plans for
earlier slices were deleted on 2026-08-20 once executed
(`git log --all -- docs/superpowers/plans` recovers them, under the path this
folder had before it moved). If you find a reference to a plan file that is
not here, the work it describes shipped.
