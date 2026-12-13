# Test Operations Documentation

When configuring tests in `tests.txt` within `.txtar` files in this directory:

*   Use `rcs` as the command prefix (e.g., `rcs log`, `rcs diff`). This convention indicates an intermediate representation between the original RCS commands and the new `gorcs` commands.
*   Only specify the first subcommand (e.g., `log`) in `tests.txt`.
*   Do not include flags in `tests.txt`.
*   All flags and toggles should be defined in the `options.conf` or `options.json` file within the `.txtar` archive as JSON fields (e.g., `{"args": ["-sRel"]}`).

## Exact payload bytes

Plain literal text entries are the default and must round-trip through TXTAR
without trimming or CRLF normalization. Avoid trailing blank separator lines in
plain text sections where exact trailing newlines matter.

Use a `.quote` outer suffix (Go double-quoted string literal) for text payloads
that TXTAR cannot represent verbatim, such as missing final LF, meaningful CRLF,
or lines shaped like `-- marker --`. Reserve `.base64` strictly for genuinely
binary payloads (such as NUL bytes or non-UTF-8 sequences).

The shared loader in `internal/testing/txtarfixture` unwraps outer `.quote` and
`.base64` suffixes right-to-left and exposes decoded payloads under their
logical filenames. Tests should request logical names, not encoded filenames.

In `generator.sh`, write native command output directly from files (or encode to
`.quote`/`.base64` directly from file stdin) rather than using shell command
substitution (`$(cat ...)`), which strips trailing newlines.
