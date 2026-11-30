package rcs

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// PrintRLog prints the RCS file information in rlog format.
func PrintRLog(w io.Writer, f *File, filename string, workingFilename string, filter Filter) error {
	return f.WriteRLog(w, filename, workingFilename, filter)
}

// WithNativeRLogFormat requests GNU rlog's layout and revision order.
type WithNativeRLogFormat bool

// WriteRLog prints the selected history. By default it uses the layout of
// PrintRLog.
func (f *File) WriteRLog(w io.Writer, filename, workingFilename string, filter Filter, ops ...any) error {
	native := false
	for _, option := range ops {
		switch value := option.(type) {
		case WithNativeRLogFormat:
			native = bool(value)
		default:
			return fmt.Errorf("unsupported rlog option %T", option)
		}
	}
	var err error
	printf := func(format string, a ...interface{}) {
		if err != nil {
			return
		}
		_, err = fmt.Fprintf(w, format, a...)
	}
	field := func(label, value string) {
		printf("%s:", label)
		if value != "" || !native {
			printf(" %s", value)
		}
	}
	text := func(value string) {
		printf("%s", value)
		if value != "" && !strings.HasSuffix(value, "\n") {
			printf("\n")
		}
	}

	if native {
		printf("\n")
	}
	printf("RCS file: %s\n", filename)
	printf("Working file: %s\n", workingFilename)
	field("head", f.Head)
	printf("\n")
	field("branch", f.Branch)
	printf("\n")

	locksStr := ""
	if f.Strict {
		locksStr = "strict"
	}
	field("locks", locksStr)
	locks := f.Locks
	var lockedBy map[string]string
	if native {
		locks = slices.Clone(locks)
		slices.Reverse(locks)
		lockedBy = make(map[string]string, len(locks))
	}
	for _, l := range locks {
		printf("\n\t%s: %s", l.User, l.Revision)
		if native {
			lockedBy[l.Revision] = l.User
		}
	}
	printf("\n")

	printf("access list:\n")
	for _, user := range f.AccessUsers {
		printf("\t%s\n", user)
	}

	printf("symbolic names:\n")
	for _, sym := range f.Symbols {
		printf("\t%s: %s\n", sym.Name, sym.Revision)
	}

	expand := f.Expand
	if expand == "" {
		expand = "kv"
	}
	printf("keyword substitution: %s\n", expand)

	history := f.RevisionHeads
	if native {
		history = f.nativeRLogOrder()
	}
	var revisionsToPrint []*RevisionHead
	for _, rh := range history {
		if filter == nil || filter.Match(rh) {
			revisionsToPrint = append(revisionsToPrint, rh)
		}
	}

	printf("total revisions: %d;\tselected revisions: %d\n", len(f.RevisionHeads), len(revisionsToPrint))
	printf("description:\n")
	if native {
		text(f.Description)
	} else {
		printf("%s", f.Description)
	}

	for _, rh := range revisionsToPrint {
		printf("----------------------------\n")
		printf("revision %s", rh.Revision)
		if user := lockedBy[rh.Revision.String()]; user != "" {
			printf("\tlocked by: %s;", user)
		}
		printf("\n")

		dateStr := string(rh.Date)
		t, e := ParseDate(dateStr, time.Time{}, nil)
		if e == nil {
			dateStr = t.Format("2006/01/02 15:04:05")
		}

		printf("date: %s;  author: %s;  state: %s;", dateStr, rh.Author, rh.State)

		// Calculate lines stats
		linesStats, e := getLinesStats(f, rh)
		if e == nil && linesStats != "" {
			printf("%s", linesStats)
		}

		if len(rh.Branches) > 0 {
			if native {
				printf("\nbranches:")
				for _, branch := range rh.Branches {
					number := branch.String()
					if dot := strings.LastIndexByte(number, '.'); dot >= 0 {
						number = number[:dot]
					}
					printf("  %s;", number)
				}
			} else {
				printf("  branches:")
				for _, b := range rh.Branches {
					printf(" %s;", b)
				}
			}
		}
		// next field is typically not shown in default rlog output unless verbose/debug

		printf("\n")

		logMsg, e := f.GetLogMessage(string(rh.Revision))
		switch {
		case e != nil:
		case !native:
			printf("%s\n", logMsg)
		case logMsg == "":
			printf("*** empty log message ***\n")
		default:
			text(logMsg)
		}
	}
	printf("=============================================================================\n")

	return err
}

func (f *File) nativeRLogOrder() []*RevisionHead {
	heads := make(map[Num]*RevisionHead, len(f.RevisionHeads))
	for _, head := range f.RevisionHeads {
		heads[head.Revision] = head
	}
	history := make([]*RevisionHead, 0, len(f.RevisionHeads))
	seen := make(map[Num]bool, len(f.RevisionHeads))
	var visit func(Num, bool)
	visit = func(first Num, trunk bool) {
		var chain []*RevisionHead
		for head := heads[first]; head != nil && !seen[head.Revision]; head = heads[head.NextRevision] {
			seen[head.Revision] = true
			chain = append(chain, head)
		}
		if trunk {
			history = append(history, chain...)
		} else {
			// Branch links run forward in the archive. rlog displays them tip first.
			for _, head := range slices.Backward(chain) {
				history = append(history, head)
			}
		}
		for _, head := range slices.Backward(chain) {
			for _, branch := range slices.Backward(head.Branches) {
				visit(branch, false)
			}
		}
	}
	visit(Num(f.Head), true)
	for _, head := range f.RevisionHeads {
		if !seen[head.Revision] {
			history = append(history, head)
		}
	}
	return history
}

func getLinesStats(f *File, rh *RevisionHead) (string, error) {
	// Standard RCS logic: if revision has odd number of dots (even number of fields), it's trunk or branch tip.
	parts := strings.Split(string(rh.Revision), ".")
	isTrunk := len(parts) == 2

	var text string
	var isReverse bool

	if isTrunk {
		// Reverse delta: stored in NextRevision
		nextRev := string(rh.NextRevision)
		if nextRev == "" {
			return "", nil // No next revision (e.g. 1.1), so no delta to compare against
		}
		// Find next revision content
		found := false
		for _, rc := range f.RevisionContents {
			if rc.Revision == nextRev {
				text = rc.Text
				found = true
				break
			}
		}
		if !found {
			return "", nil
		}
		isReverse = true
	} else {
		// Forward delta: stored in current revision
		// Find own content
		found := false
		for _, rc := range f.RevisionContents {
			if rc.Revision == string(rh.Revision) {
				text = rc.Text
				found = true
				break
			}
		}
		if !found {
			return "", nil
		}
		isReverse = false
	}

	dCount, aCount := parseDeltaStats(text)

	if isReverse {
		// Reverse delta:
		// d N M means delete M lines at N. These lines are in current revision but not in next.
		// So they are "added" in current relative to next. -> +dCount
		// a N M means add M lines at N. These lines are in next but not in current.
		// So they are "removed" in current relative to next. -> -aCount
		return fmt.Sprintf("  lines: +%d -%d", dCount, aCount), nil
	} else {
		// Forward delta:
		// d N M means delete M lines. Removed from previous. -> -dCount
		// a N M means add M lines. Added to previous. -> +aCount
		return fmt.Sprintf("  lines: +%d -%d", aCount, dCount), nil
	}
}

func parseDeltaStats(delta string) (dCount, aCount int) {
	scanner := bufio.NewScanner(strings.NewReader(delta))
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 {
			continue
		}
		cmd := line[0]
		if cmd == 'a' || cmd == 'd' {
			// Format: d<start> <count> or a<start> <count>
			// But wait, is there space after command char?
			// RCS format says: "dla count" or "ala count". "la" is line number.
			// We check if line matches pattern "d<num> <num>" or "a<num> <num>"

			parts := strings.Fields(line[1:])
			if len(parts) >= 2 {
				count, err := strconv.Atoi(parts[1])
				if err != nil {
					continue // Not a command line
				}
				// Also check if parts[0] is number
				if _, err := strconv.Atoi(parts[0]); err != nil {
					continue
				}

				if cmd == 'a' {
					aCount += count
					// Skip 'count' lines of data
					for i := 0; i < count; i++ {
						if !scanner.Scan() {
							break
						}
					}
				} else {
					dCount += count
				}
			}
		}
	}
	return
}
