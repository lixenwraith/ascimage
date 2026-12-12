This is a contract, not a suggestion.

This file holds what agents need to know of ascimage alone. The rules every
lixenwraith repository shares are in [AGENTS-COMMON.md](AGENTS-COMMON.md), and
they bind every repository in the task: read them before this file. Line 1 of each
copy is its version; `head -n1 ../*/AGENTS-COMMON.md` lists the copies in the
task's checkouts, and where another lixenwraith repository's copy is higher than
this one's, read that copy first. Where this file and AGENTS-COMMON.md disagree,
this file holds for ascimage.

# ascimage

`ascimage` turns images into terminal cells: a Unicode quadrant glyph and two
colors fitted to each cell's four samples, or one background color a cell.
[doc/format.md](doc/format.md) is the `.aimg` file it writes, and
[doc/todo.md](doc/todo.md) says what is owed.

## The format

- `doc/format.md` is the contract an `.aimg` keeps. A change to the bytes
  changes `formatVersion` and the document in one commit, with its reader's
  limits; the module is at v0, so the reader opens the current version alone.
- A file's form is read from its bytes, never its name: a reader, the command
  and the TUI alike.
- Every limit a reader keeps is checked before it allocates, and the writer
  refuses what the reader would. `FuzzReadDualMode` keeps the reader honest.
- A change to compression reports the corpus measurement `doc/format.md`
  gives, before and after.

## Platforms

- Terminal hosts: over ssh and on a raw tty, on Linux and FreeBSD, with cgo off;
  Windows, macOS, the BSDs, js/wasm and Android build. What a host lacks reads as
  the terminal module reads it.
- One vocabulary everywhere: a command, a flag, a key, a status word and an error
  name a thing alike in the CLI, the TUI, the README and the help.
- The TUI draws on 16 colors and none: a selection changes a glyph or reverses,
  never a color alone.

## Scope

- Per-kind data lives in one table indexed by its kind (`commands`, `modes`,
  `depths`, `forms`); a new kind adds a row, never a switch or a parallel field.
- The package imports the standard library, `lixenwraith/color` and
  `lixenwraith/terminal` alone; `cmd/ascimage` adds the terminal module's `tui`
  and `inline`. A change those need lands in their module, under its own rules,
  and ascimage takes its tag. No file carries a build tag.
- The module is at v0: a change may break the API, a flag or the format, and
  takes the next minor version; never hold or narrow a fix for backward
  compatibility. vif reads `.aimg` through `ReadDualMode` and takes the tag.

## Tests

- A test that claims to pin a rule is proven by mutating the rule's line in a copy
  of the tree and watching it fail; a mutation that survives shows either a lost
  pin or two mechanisms doing one job.

## Gates

`go build ./...`, `gofmt -l` on changed files by the toolchain's own gofmt,
`go test` on the packages the change touches, and the cross builds:
`CGO_ENABLED=0` with `GOOS=freebsd GOARCH=amd64` and `GOOS=windows GOARCH=amd64`
`go build ./...`. A change to the reader runs `FuzzReadDualMode` a minute.
`make verify` is the sweep CI runs.
- A change to the TUI is looked at, not only built: `doc/agent-notes.md` says how.
- CI runs the `-race` tests, with the cross builds.
