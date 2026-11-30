# Test Operations Documentation

When configuring tests in `tests.txt` within `.txtar` files in this directory:

*   Use `rcs` as the command prefix (e.g., `rcs log`, `rcs diff`). This convention indicates an intermediate representation between the original RCS commands and the new `gorcs` commands.
*   Only specify the first subcommand (e.g., `log`) in `tests.txt`.
*   Do not include flags in `tests.txt`.
*   All flags and toggles should be defined in the `options.conf` or `options.json` file within the `.txtar` archive as JSON fields (e.g., `{"args": ["-sRel"]}`).

## Exact payload bytes

Plain entries follow TXTAR's line-oriented format. Use an entry such as
`expected.txt.base64` when the working file contains binary bytes, CRLF, or no
final LF, or when an exact byte comparison is needed. The runner decodes the
entry as `expected.txt`. Use the encoded name alone for each payload.

In `generator.sh`, encode the native command's output directly from its file
with `base64 < expected.txt`. Shell command substitution around `cat` drops
trailing newlines. Capture the expectation from GNU RCS before encoding it.
