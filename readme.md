# Golang RCS

`go-rcs` is a library for parsing and interacting with [RCS (Revision Control System)](https://en.wikipedia.org/wiki/Revision_Control_System) files in Go. It allows you to read RCS files (typically ending in `,v`), inspect their revision history, and access metadata and content.

This project was created to fill a gap in the Go ecosystem for handling RCS files. It supports parsing headers, revision metadata, and content, and provides utilities for managing revision histories.

## Features

- **Parse RCS Files:** Read RCS files into structured Go objects.
- **Inspect Revisions:** Access revision metadata like author, date, state, and commit messages.
- **Read Content:** Retrieve the log messages and raw text content of revisions.
- **Handle Metadata:** Parse headers, descriptions, locks, strict locking, access lists, symbols, and other RCS metadata.

## Installation

### Library

To install the library for use in your own Go programs:

```bash
go get github.com/arran4/golang-rcs
```

### Tool

### GitHub Releases
Download binaries from: https://github.com/arran4/golang-rcs/releases

### Go install
```bash
go install github.com/arran4/golang-rcs/cmd/gorcs@latest
```

### Native packages
- Debian/Ubuntu (`.deb`): see Releases assets
- RPM (`.rpm`): see Releases assets
- Alpine (`.apk`): see Releases assets
- Arch (`.pkg.tar.zst` or repo): see Releases assets

## Usage

Here is a simple example of how to parse an RCS file and list its revision history:

```go
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/arran4/golang-rcs"
)

func main() {
	fileName := "example.go,v"
	f, err := os.Open(fileName)
	if err != nil {
		log.Panicf("Error opening file: %s", err)
	}
	defer f.Close()

	// Parse the RCS file
	rcsFile, err := rcs.ParseFile(f)
	if err != nil {
		log.Panicf("Error parsing RCS file: %s", err)
	}

	fmt.Printf("Head: %s\n", rcsFile.Head)
	fmt.Printf("Description: %s\n", rcsFile.Description)

	// Iterate over revision headers
	for _, rh := range rcsFile.RevisionHeads {
		fmt.Printf("Revision %s\n", rh.Revision)

		// Parse DateTime string to time.Time
		date, err := rh.Date.DateTime()
		if err != nil {
			log.Printf("Error parsing date: %s", err)
		} else {
			fmt.Printf("  Date:   %s\n", date.Format(time.RFC3339))
		}

		fmt.Printf("  Author: %s\n", rh.Author)
		fmt.Printf("  State:  %s\n", rh.State)
	}
}
```

## Modifying RCS Files

You can also modify the parsed structure and serialize it back to an RCS file string.

```go
	// Modify description
	rcsFile.Description = "Updated description via golang-rcs"

	// Add a new lock
	rcsFile.Locks = append(rcsFile.Locks, &rcs.Lock{
		User:     "jules",
		Revision: "1.2",
	})

	// Print back to stdout (or file)
	fmt.Println(rcsFile.String())
```

## Data Structures

The library exposes several key structures that represent the contents of an RCS file.

### `File`
The top-level structure representing a parsed RCS file.

| Field | Type | Description |
| :--- | :--- | :--- |
| `Head` | `string` | The revision number of the head revision. |
| `Branch` | `string` | The default branch (if any). |
| `Access` | `bool` | Whether the access list is present. |
| `AccessUsers` | `[]string` | List of users in the access list. |
| `Symbols` | `[]*Symbol` | List of symbolic names. |
| `Locks` | `[]*Lock` | List of locks held on the file. |
| `Strict` | `bool` | Whether strict locking is enabled. |
| `Integrity` | `string` | Integrity configuration string. |
| `Comment` | `string` | Comment prefix string. |
| `Expand` | `string` | Keyword expansion mode (e.g., `@kv@`). |
| `Description` | `string` | The description of the file. |
| `RevisionHeads` | `[]*RevisionHead` | Metadata for each revision in the file. |
| `RevisionContents` | `[]*RevisionContent` | The actual content (log and text) for each revision. |

### `Lock`
Represents a lock on a revision.

| Field | Type | Description |
| :--- | :--- | :--- |
| `User` | `string` | The user holding the lock. |
| `Revision` | `string` | The revision locked. |
| `Strict` | `bool` | Whether it is a strict lock. |

### `RevisionHead`
Contains metadata about a specific revision.

| Field | Type | Description |
| :--- | :--- | :--- |
| `Revision` | `Num` | The revision number (e.g., "1.1"). |
| `Date` | `DateTime` | The date and time string of the revision. |
| `Author` | `ID` | The username of the author. |
| `State` | `ID` | The state of the revision (e.g., "Exp"). |
| `Branches` | `[]Num` | List of branches starting from this revision. |
| `NextRevision` | `Num` | The revision number of the next revision in the sequence. |
| `CommitID` | `Sym` | The Commit ID of the revision (if present). |

### Custom Types

The library uses several custom types which are underlying `string` types. They are provided to improve code readability and implement the `fmt.Stringer` interface. You can cast them to `string` if needed, or use them directly in contexts that accept `fmt.Stringer` (like `fmt.Printf`).

*   **`Num`** (underlying `string`): Represents a revision number (e.g., "1.1", "1.2.3.4").
*   **`ID`** (underlying `string`): Represents an identifier, such as an author name or state.
*   **`Sym`** (underlying `string`): Represents a symbolic name or commit ID.
*   **`DateTime`** (underlying `string`): Represents a raw RCS date string (e.g., "2022.03.23.13.18.09"). It provides a method `.DateTime()` which returns `(time.Time, error)` to parse the string into a standard Go `time.Time` object.

### `RevisionContent`
Contains the log message and text content for a revision.

| Field | Type | Description |
| :--- | :--- | :--- |
| `Revision` | `string` | The revision number. |
| `Log` | `string` | The commit log message. |
| `Text` | `string` | The raw text content of the revision. |

## Program: gorcs

This repository includes a utility program `gorcs` with subcommands.

Use `gorcs help <command> [subcommand ...]` for command-specific help and
`gorcs help -deep` for the full command tree.

Use `gorcs --mmap <command>` (or `-m`) to opt into memory-mapped input for
`format`, `from-json`, `from-markdown`, `list-heads`, `normalize-revisions`,
`to-json`, and `validate`. These commands also accept `--use-mmap` locally.

Use `gorcs -- <command>` to end root option parsing explicitly.
Invalid root flags exit with status 2. An unknown command or invalid
subcommand flag exits with status 1.

Regenerate the command tree from the declarations in `internal/cli` with
`go generate ./internal/cli`. The pinned generator uses Go 1.26. The application
still builds with Go 1.24.

### `gorcs branches default set`

> **Note:** File modifications are beta.

Sets the default branch header in one or more RCS files. Provide the branch revision (for example `1.1.1.1`), and `gorcs` stores the default branch form (`1.1.1`).
Use unsigned numeric components. The edit preserves the rest of the archive.

**Usage:**

```shell
gorcs branches default set -name <name> [file1 file2 ...]
```

**Example:**

```shell
gorcs branches default set -name 1.1.1.1 file.txt
```

### `gorcs list-heads`

A simple tool to list revisions in specified RCS files.

**Usage:**

```shell
gorcs list-heads [file1,v file2,v ...]
```

**Example:**

```shell
> gorcs list-heads testinput.go,v
Parsing:  testinput.go,v
1.6 on 2022-03-23 13:22:51 +1100 AEDT by arran
1.5 on 2022-03-23 13:22:34 +1100 AEDT by arran
1.4 on 2022-03-23 13:22:03 +1100 AEDT by arran
1.3 on 2022-03-23 13:21:35 +1100 AEDT by arran
1.2 on 2022-03-23 13:20:39 +1100 AEDT by arran
1.1 on 2022-03-23 13:18:09 +1100 AEDT by arran
```

### `gorcs normalize-revisions`

> **Note:** File modifications are beta.

Align trunk revision numbers across files by timestamp, starting at `1.0`.
Branches retain their history and follow the renumbered branch points. Locks
and symbolic names follow the revisions they reference. If a trunk has
duplicate or out-of-order timestamps, or an archive has an unresolved
revision reference, the command refuses the batch before changing any file.

The command rechecks archive contents before replacing files in the batch.
If an archive changes before rollback, the command preserves the newer file
and reports the path of its recovery copy.

**Usage:**

```shell
gorcs normalize-revisions [-pad-commits] [file1,v file2,v ...]
```

**Flags:**

- `-pad-commits` inserts a revision at each missing trunk timestamp. It copies
  the contents of the preceding revision, or the first revision when padding
  before the start of a history.

**Example Scenario:**

Imagine these two files:

```shell
> gorcs list-heads file1.go,v
Parsing:  file1.go,v file2.go,v
1.2 on 2022-03-23 15:01:01 +1100 AEDT by arran
1.1 on 2022-03-23 13:01:01 +1100 AEDT by arran
> gorcs list-heads file2.go,v
Parsing:  file2.go,v
1.3 on 2022-03-23 15:01:01 +1100 AEDT by arran
1.2 on 2022-03-23 14:01:01 +1100 AEDT by arran
1.1 on 2022-03-23 13:01:01 +1100 AEDT by arran
```

Notice how revision 1.2 in `file1.go,v` occurs at 15:01:01, while revision 1.3 in `file2.go,v` occurs at the same time.

The `gorcs normalize-revisions` program will align the revision numbers to match based on their timestamps:

```shell
> gorcs normalize-revisions file1.go,v file2.go,v
> gorcs list-heads file1.go,v
Parsing:  file1.go,v file2.go,v
1.3 on 2022-03-23 15:01:01 +1100 AEDT by arran
1.1 on 2022-03-23 13:01:01 +1100 AEDT by arran
> gorcs list-heads file2.go,v
Parsing:  file2.go,v
1.3 on 2022-03-23 15:01:01 +1100 AEDT by arran
1.2 on 2022-03-23 14:01:01 +1100 AEDT by arran
1.1 on 2022-03-23 13:01:01 +1100 AEDT by arran
```

### `gorcs to-json`

Parses one or more RCS files and outputs their contents as JSON.

Archives with valid UTF-8 use the structured RCS JSON format. If an archive
contains invalid UTF-8, the output is a JSON object with the
`$gorcs_archive_v1` field containing the original archive bytes in Base64.

**Usage:**

```shell
gorcs to-json [-o output_file] [-f] [file1,v ...]
```

- **Output:** By default, creates a `.json` file for each input file (e.g., `file.v` -> `file.v.json`).
- `-o`: Specify output file (only valid with a single input file).
- `-f`: Allow replacing an existing output. The command checks whether the
  destination changed or appeared while conversion was in progress.
- `-` as input file reads from stdin (outputs to stdout unless `-o` is used).

Example:

```shell
cat file1.go,v | gorcs to-json - > file1.json
```

### `gorcs from-json`

> **Note:** File modifications are beta.

Parses one or more JSON files (generated by `to-json`) and outputs them as RCS files.
For the `$gorcs_archive_v1` format, validates the decoded RCS archive and
writes its original bytes.

**Usage:**

```shell
gorcs from-json [-o output_file] [-f] [file1.json ...]
```

- **Output:** By default, removes the `.json` extension (e.g., `file.v.json` -> `file.v`).
- `-o`: Specify output file (only valid with a single input file).
- `-f`: Allow replacing an existing output. The command checks whether the
  destination changed or appeared while conversion was in progress.
- `-` as input file reads from stdin (outputs to stdout unless `-o` is used).

Example:

```shell
cat file1.json | gorcs from-json - > file1.go,v
```

Structured JSON preserves the values of CVS revision phrases. On import, words
that can appear unquoted in RCS are written without quotes. The JSON format
stores the phrase values without their original quoting.

### `gorcs to-markdown`

Parses one or more RCS files and outputs their contents as a simplified Markdown representation.

Blockquotes hold the integrity value, comment leader, description, revision
logs, and revision text. Each source line gets a `> ` prefix. A final empty
quote line records a final LF. Keep the original quote whitespace and line
endings when editing the document.

Revisions with CVS or other extension phrases have a `Phrases` blockquote with
semicolon-terminated RCS phrases. For example, `hardlinks @file name@;` preserves
the quoted filename. Strict locking is recorded as either `true` or `false`.

**Usage:**

```shell
gorcs to-markdown [-o output_file] [-f] [file1,v ...]
```

- **Output:** By default, creates a `.md` file for each input file (e.g., `file.v` -> `file.v.md`).
- `-o`: Specify output file (only valid with a single input file).
- `-f`: Allow replacing an existing output. The command checks whether the
  destination changed or appeared while conversion was in progress.
- `-` as input file reads from stdin.

Example:

```shell
cat file1.go,v | gorcs to-markdown - > file1.md
```

### `gorcs from-markdown`

> **Note:** File modifications are beta.

Parses one or more Markdown files (generated by `to-markdown`) and outputs them as RCS files.

The first nonblank Markdown line determines the document's line separator.
Bytes before that separator in a quote belong to the archived field.
Import restores an empty access list when the document lists no users. Older
documents without a `Strict` field import with strict locking.

In revision tables, escape a literal pipe with a backslash, as in
`Exp\|Review`.

**Usage:**

```shell
gorcs from-markdown [-o output_file] [-f] [file1.md ...]
```

- **Output:** By default, removes the `.md` extension (e.g., `file.v.md` -> `file.v`).
- `-o`: Specify output file (only valid with a single input file).
- `-f`: Allow replacing an existing output. The command checks whether the
  destination changed or appeared while conversion was in progress.
- `-` as input file reads from stdin.

Example:

```shell
cat file1.md | gorcs from-markdown - > file1.go,v
```

### `gorcs format`

Parse an RCS archive and write it in normalized RCS format.

```shell
gorcs format [-o OUTPUT] [-f] [--keep-truncated-years] [file1,v ...]
```

- Use `-o -` for stdout, or `-o OUTPUT` with a single input to write a file.
- With archive paths and no `-o`, use `-f` to format the inputs in place.
  With `-o OUTPUT`, `-f` permits replacing that output.
- Use `-` as the input to read stdin. A stdin input defaults to stdout.
- Use `--keep-truncated-years` to retain two-digit years.
- For a forced write, the command checks readable destinations by contents and
  file metadata. It uses file metadata for write-only destinations. If it detects
  a change while preparing the replacement, it preserves the destination.

### `gorcs validate`

Parse and re-serialize an RCS archive to check that it is readable.
It uses the same input and output rules as `gorcs format`.

```shell
gorcs validate [-o OUTPUT] [-f] [file1,v ...]
```

The Go checkout API returns raw revision text by default. To opt into GNU RCS
keyword substitution, pass `rcs.WithKeywordMode("kv")` to `File.Checkout`.
Use `rcs.WithKeywordSource(archivePath)` for path keywords. A
`rcs.WithKeywordSet{"Revision"}` replaces the default selection, and a later
`rcs.WithKeyword("Author")` adds to that selection.
Pass `rcs.WithRevisionCeiling(true)` to allow a numeric selector to resolve to
the greatest available revision at or below it on the same branch.

### `gorcs ci` (alias `checkin`)

> **Note:** File modifications are beta.

Checks in a revision to an RCS file.

```bash
gorcs ci [-q] [-l[REV]] [-u[REV]] [-r <REV>] [-f[REV]] [-m <MSG>] [-w <USER>] [-s <STATE>] [-d <DATE>] [-z <ZONE>] [file ...]
```

- `-l[REV]`: Check in and lock — keep working file writable.
- `-u[REV]`: Check in and unlock — keep working file read-only.
- `-r <REV>`: Set the revision number explicitly (e.g., `-r1.5`).
- `-f[REV]`: Force checkin even when text is unchanged from head.
- `-m <MSG>`: Log message for the new revision.
- `-w <USER>`: Override author name (defaults to current user).
- `-s <STATE>`: Set revision state (Exp, Stab, Rel, ...).
- `-d <DATE>`: Override checkin date.
- `-z <ZONE>`: Timezone for date parsing.
- `-q`: Quiet mode.

Without `-l` or `-u`, the working file is removed after checkin (traditional RCS behavior).

**Limitations:**

- Working-file text is preserved without adding a trailing newline.
- Only trunk revisions (`N.M`) are supported. Explicit branch checkins
  (e.g. `-r1.1.1.1`) are rejected.

### `gorcs co` (alias `checkout`)

Check out a revision and optionally update its lock. For a working path
such as `dir/file`, lookup tries `dir/RCS/file,v`, `dir/file,v`, and
`dir/RCS/file` in order. A `,v` path or a path within an `RCS` directory
names the archive directly. An archive argument alone checks out the
working basename in the current directory. Supply both arguments to
choose the working path.
With strict locking, a checkout without `-l` creates a read-only file, even
when the caller already holds the lock. An existing lock can be released by
its owner with `-u`.
Without an explicit revision, `-l` and `-u` select the caller's sole
locked revision when they have one. A new lock preserves any existing
lock on a different revision. If the caller already holds multiple
locks, checkout rejects lock changes before writing content. A lock edit
preserves the surrounding archive bytes.

```bash
gorcs co [-f[REV]] [-q] [-r REV] [-l[REV]] [-u[REV]] [-p[REV]] [-M[REV]] [-T] [-k MODE] [-s STATE] [-d DATE] [-z ZONE] [-w USER] file ...
```

- `-f[REV]` and `--force` replace a writable working file. Attach a revision or symbolic name to `-f` to select it, as in `-f1.1`.
  Checkout preserves edits detected while preparing the replacement, including
  same-size edits to readable files.
- `-r REV`: Select a revision or symbolic name. Use `-r'$'` to read the
  revision from expanded keywords in the working file.
- `-l[REV]`, `-u[REV]`: Lock or unlock the selected revision.
- `-p[REV]`: Print the revision to stdout without replacing the working file.
- `-M[REV]`: Set the written working file's modification time to the selected
  revision's date. Attach a selector to `-M` or give the revision separately.
  Print mode preserves the working file's timestamp.
- `-T`: Preserve the archive's modification time when changing its locks.
- `-k MODE`: Choose `kv`, `kvl`, `k`, `o`, `b`, or `v`. By default, use the archive's mode, falling back to `kv`.
- `-s STATE`: Select revisions with this state. Without a revision, selection starts on the archive's default branch.
- `-d DATE`: Select the most recent matching revision at or before the date.
  A date in `YYYY-MM-DD` or `YYYY/MM/DD` form means midnight in the selected time zone.
- `-z ZONE`: Set the time zone for date parsing and keyword output.
- `-w USER`: Apply lock operations as the given user.
- `-q`: Suppress status output.

With several files, checkout continues after a file-specific refusal and
returns status 1 if any operand failed. A malformed archive, failed
revision reconstruction, or failed output write stops the batch.

An initialized archive with zero revisions yields an empty checkout, subject
to the usual overwrite checks. Lock flags still control the working file's
permissions.

Both `co` and `diff` treat a complete revision number as an upper bound on its
branch. If `1.2` is missing, `-r1.2` selects `1.1` when it is available on the
same branch. For checkout, a date or state filter must match the revision
selected by a complete number. With a branch selector, the filters can select
an earlier revision on that branch. Use `.2` for revision `2` on the default
branch, or `.` for its tip. A symbolic name can stand in for part of a
revision number. If `SIDE` names branch `1.1.2`, `SIDE.2` selects the same
revision as `1.1.2.2`.

### `gorcs diff`

Compare a working file with the archive's default revision. Pass `-r REV`
once to choose the archive revision, or twice to compare two archived
revisions without a working file. Accepts revision numbers, branch numbers,
and symbolic names. Use `-r'$'` to read either revision from expanded
keywords in the working file. The comparison preserves both input files.

```shell
gorcs diff file.txt
gorcs diff -rREL -u file.txt
gorcs diff -r1.1 -r1.2 -n file.txt,v
```

Output is a normal diff by default. Use `-u` or `-c` for unified or context
output, `-U NUM` or `-C NUM` to set the number of context lines, and `-n`
for an RCS edit script. `-a` treats binary inputs as text and `-q` suppresses
progress messages. `-k MODE` sets keyword substitution and `-z ZONE` sets the
time zone for labels and keyword substitution. The exit status is `0` for
equal inputs, `1` for differences, and `2` for comparison errors, including
an archive with zero revisions.

### `gorcs merge`

Apply changes between two archive revisions to a working file. Supply the
base with `-r REV`. The incoming revision defaults to the latest revision on
the archive's default branch. A second `-r REV` selects it explicitly.
Use `-r'$'` to read either revision from expanded keywords in the working
file.

```shell
gorcs merge -rBASE file.txt
gorcs merge -A -r1.1 -r1.3 file.txt
gorcs merge -pBASE file.txt
```

`-p` writes the result to stdout and `-q` suppresses progress and conflict
diagnostics. You can attach a single base selector to either flag. Supply two
selectors with `-r`. `-E` marks overlapping changes by default. `-A` also
shows the base and reports identical changes on both sides. Use `-k MODE`
and `-z ZONE` to control keyword substitution.

When both selectors resolve to the same revision, the working file stays
untouched. With `-p`, a symlink or hard link can supply the working contents.
An in-place merge between distinct revisions requires a writable regular working
file and rejects symlinks and hard links to the archive.

A clean merge exits `0`. A conflict exits `1` and delivers the result with
markers. A working file that cannot be read, an attempt to overwrite a read-only
one, or an archive with zero revisions also exits `1`. Archive read and
staged-write failures exit `2`. The working file is replaced only after the
result is staged.

Repeated lines can admit several valid alignments. A deletion may align with a
later identical line and overlap an edit on that line. A different line after a
repeated run, or a wholly unchanged preceding run at EOF, can anchor a shared
deletion. When a deletion crosses into the final run, the merge can separate
its leading line from the deletion shared by both sides. An intact run can also
anchor a deletion after a replacement. A deletion can join an earlier deletion
across a repeated run, including across an insertion in the run. A two-line
deletion spanning different runs can also separate into edits on either side
of the repeated context. An insertion split from a replacement can stay at the
start of the next run or join a nearby deletion when it duplicates the
intervening line. Extra copies of a repeated line can also join a later
replacement when they cover the matching context. Matching insertions can
reveal separate replacements around repeated context. Some conflict boundaries
and exit statuses still differ from GNU `rcsmerge`.

### `gorcs clean`

Remove working files that match the selected revision byte for byte after
keyword substitution. With no filenames, inspect the current directory.
For an initialized archive with zero revisions, default selection matches an
empty working file. An explicit revision selector requires a stored revision.

```shell
gorcs clean [-n[REV]] [-u[REV]] [-r[REV]] [-k MODE] [-z ZONE] [-T] [-q[REV]] [file ...]
```

Use `-n` to preview removals and unlocks. Use `-u` to unlock a matching revision
held by the current user. Without a revision, `-u` selects the caller's sole
lock when they have one. Specify a revision if the caller holds multiple locks.
Use `-r'$'` to select the revision from expanded working-file keywords.
The byte comparison also recognizes an intact checkout made with a
symbolic name for the same revision.
Clean uses the same revision ceilings and compound selectors as checkout.
Use the same `-z ZONE` as the original checkout to compare expanded keyword dates.
Unlocking preserves the surrounding archive bytes. Use `-T` to preserve
the archive's modification time when unlocking. Modified files and files
locked by another user are preserved. `gorcs locks clean` only unlocks and
preserves the working file.
Use `-q` to suppress output and `-qREV` to also select a revision. Existing
short flag groups such as `-qn` keep their meaning. Use
`--quiet-revision=REV` for a symbolic name that resembles a short flag group.
Conflicting explicit revision selectors fail before clean changes any files.

### `gorcs locks`

> **Note:** File modifications are beta.

Manage locks and strict locking mode on RCS files.

**Usage:**

```shell
gorcs locks <subcommand> [flags] [files...]
```

**Subcommands:**

*   `lock`: Sets a lock for the current user on a specific revision.
*   `unlock`: Removes a lock for the current user on a specific revision.
*   `clean` (or `clear`): Unlocks the revision if the working file is unmodified.
*   `strict`: Enables strict locking mode.
*   `nonstrict`: Disables strict locking mode.

**Flags:**

*   `-revision`: The revision number to operate on (required for `lock` and `unlock`).

**Examples:**

```shell
# Lock revision 1.1
gorcs locks lock -revision 1.1 file.txt

# Unlock revision 1.1
gorcs locks unlock -revision 1.1 file.txt

# Enable strict locking
gorcs locks strict file.txt

# Disable strict locking
gorcs locks nonstrict file.txt

# Unlock if working file is unmodified (like rcsclean -u)
gorcs locks clean file.txt
```

`gorcs locks lock` moves your first lock to the requested revision by default.
Pass `--keep-existing` to retain your other locks, as GNU RCS does.
The revision must exist, and a lock held by another user stays in place.
`gorcs locks clean` and its `clear` alias keep the working file.

### `gorcs init`

> **Note:** File modifications are beta.

Creates and initializes a new RCS file.

```bash
gorcs init [-t <description>] [file ...]
```

- `-t <description>`: Set the initial description.


**Example:**

```shell
gorcs init -t "Initial Description" file.txt
```

### `gorcs description set`

Replace the description of an existing archive. Pass `--text` for inline text,
`--from` to read the description from a file, or `--text=` to clear it. The
command preserves the revision data and other archive fields byte for byte.

```shell
gorcs description set --text 'Updated description' file.txt,v
gorcs description set --from description.txt RCS/file.txt,v
```

### `gorcs symbols set` and `gorcs symbols remove`

Assign a symbolic name to a revision or branch with `symbols set`. The target
can be numeric or refer to an existing name. Omit `--revision` to select the
latest revision on the default branch. A branch number with a trailing dot,
such as `1.2.2.`, selects that branch's latest revision. Use `--revision '$'`
to read an expanded revision keyword from the corresponding working file.
Use `--replace` to move an existing name to a different target.
`symbols remove` deletes a name.

```shell
gorcs symbols set --name REL --revision 1.2 file.txt,v
gorcs symbols set --name CHECKED_OUT --revision '$' RCS/file.txt,v
gorcs symbols set --name REL --revision 1.3 --replace file.txt,v
gorcs symbols remove --name REL file.txt,v
```

### `gorcs access-list copy`

> **Note:** File modifications are beta.

Copies the access list from one RCS file to one or more other RCS files. This replaces the access list of the target files with the one from the source file.

**Usage:**

```shell
gorcs access-list copy -from <source_file,v> <target_file1,v> [target_file2,v ...]
```

- `-from`: The source RCS file to read the access list from.

**Example:**

```shell
gorcs access-list copy -from template.txt,v file1.txt,v file2.txt,v
```

### `gorcs access-list append`

> **Note:** File modifications are beta.

Appends the access list from one RCS file to one or more other RCS files, avoiding duplicates.

**Usage:**

```shell
gorcs access-list append -from <source_file,v> <target_file1,v> [target_file2,v ...]
```

- `-from`: The source RCS file to read the access list from.

**Example:**

```shell
gorcs access-list append -from new_users.txt,v file1.txt,v
```

### `gorcs log message change`

> **Note:** File modifications are beta.

Changes the log message for a specific revision in one or more RCS files.
The new message is stored as supplied. Bytes outside the selected log field
retain their original formatting.

**Usage:**

```shell
gorcs log message change -rev <revision> -m <message> [file1,v ...]
```

- `-rev`: The revision number to update.
- `-m`: The new log message.

**Example:**

```shell
gorcs log message change -rev 1.2 -m "Updated commit message" file.v
```

### `gorcs log message print`

Prints the log message for a specific revision in one or more RCS files.

**Usage:**

```shell
gorcs log message print -rev <revision> [file1,v ...]
```

- `-rev`: The revision number to query.

**Example:**

```shell
gorcs log message print -rev 1.2 file.v
```

### `gorcs log message list`

Lists all log messages for one or more RCS files.

**Usage:**

```shell
gorcs log message list [file1,v ...]
```

**Example:**

```shell
gorcs log message list file.v
```

### `gorcs state alter`

> **Note:** File modifications are beta.

Sets the state for a revision in one or more RCS files.
The state must be an RCS identifier. The edit preserves the rest of the archive.

**Usage:**

```shell
gorcs state alter [-state <state>] [-rev <revision>] [file1,v ...]
```

- `-state`: The new state (e.g., "Rel"). Defaults to "Exp" if not provided.
- `-rev`: The revision to update. Defaults to the head revision if not provided.
- 
**Example:**

```shell
gorcs state alter -state Rel -rev 1.2 file.v
gorcs state alter file.v # Resets state to Exp on head revision
```

> **Note:** This command is aliased as `alter` to avoid conflict with `branches default set` in the current implementation.

### `gorcs state get`

Gets the state for a revision in one or more RCS files.

**Usage:**

```shell
gorcs state get [-rev <revision>] [file1,v ...]
```

- `-rev`: The revision to query. Defaults to the head revision if not provided.

**Example:**

```shell
gorcs state get -rev 1.2 file.v
```

### `gorcs state ls`

Lists states for all revisions in one or more RCS files.

**Usage:**

```shell
gorcs state ls [file1,v ...]
```

**Example:**

```shell
gorcs state ls file.v
```

> **Note:** This command is aliased as `ls` to avoid conflict with `log message list` in the current implementation.

### `gorcs revisions delete`

Delete revisions from an archive. Supply a revision, a symbolic name, a
branch selector for its latest revision, or an inclusive revision range.
Use `:REV` for the beginning through that revision on its branch and `REV:`
for that revision through the end of its branch.

```shell
gorcs revisions delete -o1.2 file.txt
gorcs revisions delete --range 1.2.2.1:1.2.2.3 file.txt,v
```

The operation refuses to delete a locked revision or a branch point.
It preserves the working file, symbolic mappings, and all archive bytes
unrelated to the deletion. A symbol that names a deleted revision can still
select an earlier revision under the normal checkout rules.

### `gorcs log`

Prints information about the RCS file, similar to `rlog`. It supports filtering revisions by state and other criteria.

**Usage:**

```shell
gorcs log [-s <State>] [-F <filter_expression>] [file1,v ...]
```

- `-s` filters by state and uses GNU `rlog` formatting. It accepts
  comma-separated states such as `-s Rel,Prod`.
- `-F`, `--filter`: Filter by expression. Supported syntax:
  - `state=<value>` or `s=<value>`
  - `state in (<value1> <value2> ...)`
  - `expression OR expression` or `expression || expression`
  - 
**Example:**

```shell
gorcs log -s Rel file.v
gorcs log --filter "state=Exp || state=Prod" file.v
```

## License

MIT.

### `gorcs comment leader`

Print an archive's comment leader with `gorcs comment leader file.txt,v`.
Use `gorcs comment leader set --leader '# ' file.txt,v` to set it or
`--leader=''` to clear it. Use `gorcs comment leader list` to show common leaders.
The set command preserves archive bytes outside the comment field and its
line when the field occupies a line of its own.

### Edit archive access lists

Use `gorcs access-list show file.txt,v` to display the list. Add or remove
users with `gorcs access-list add -u alice -u bob file.txt,v` or
`gorcs access-list remove -u alice file.txt,v`. Use
`gorcs access-list remove --all file.txt,v` to clear the list.
Access-list edits preserve a target archive that changes while the command is
preparing the update.
