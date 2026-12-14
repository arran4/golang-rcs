package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	rcs "github.com/arran4/golang-rcs"
)

type DateSorter struct {
	dates []time.Time
}

func (d DateSorter) Len() int { return len(d.dates) }

func (d DateSorter) Less(i, j int) bool { return d.dates[i].Before(d.dates[j]) }

func (d DateSorter) Swap(i, j int) { d.dates[j], d.dates[i] = d.dates[i], d.dates[j] }

// NormalizeRevisionsCommand is a subcommand `gorcs normalize-revisions` -- Normalize revision numbers
//
// Flags:
//
//	rt: (from parent) Injectable runtime dependencies
//	padCommits: -p --pad-commits pad commits with empty commits
//	globalMmap: (from parent) Apply the global mmap setting
//	useMmap: --use-mmap Use a memory-mapped input file
//	files: ... List of files to process
func NormalizeRevisionsCommand(rt *Runtime, padCommits, useMmap, globalMmap bool, files ...string) error {
	return normalizeRevisionsWithRuntime(rt, padCommits, useMmap || globalMmap, files...)
}

func NormalizeRevisions(padCommits, useMmap bool, files ...string) error {
	return normalizeRevisionsWithRuntime(nil, padCommits, useMmap, files...)
}

func normalizeRevisionsWithRuntime(rt *Runtime, padCommits, useMmap bool, files ...string) error {
	files, err := ensureFiles(files, rt)
	if err != nil {
		return err
	}
	archives := make([]*normalizationArchive, 0, len(files))
	targets := make(map[string]bool, len(files))
	datesSeen := make(map[time.Time]bool)
	var dates []time.Time
	for _, path := range files {
		archive, err := readNormalizationArchiveWithRuntime(rt, path, useMmap)
		if err != nil {
			return fmt.Errorf("prepare %s: %w", path, err)
		}
		if targets[archive.path] {
			return fmt.Errorf("archive provided more than once: %s", path)
		}
		targets[archive.path] = true
		archives = append(archives, archive)
		for _, revision := range archive.trunk {
			if !datesSeen[revision.date] {
				datesSeen[revision.date] = true
				dates = append(dates, revision.date)
			}
		}
	}
	sort.Sort(DateSorter{dates})
	dateSlots := make(map[time.Time]int, len(dates))
	for slot, date := range dates {
		dateSlots[date] = slot
	}
	for _, archive := range archives {
		if err := archive.normalize(dates, dateSlots, padCommits); err != nil {
			return fmt.Errorf("normalize %s: %w", archive.path, err)
		}
	}
	return writeNormalizedArchives(archives)
}

type normalizationArchive struct {
	rt             *Runtime
	path           string
	before         os.FileInfo
	originalDigest [sha256.Size]byte
	file           *rcs.File
	trunk          []datedTrunkRevision
}

type datedTrunkRevision struct {
	header *rcs.RevisionHead
	date   time.Time
}

func readNormalizationArchive(path string, useMmap bool) (*normalizationArchive, error) {
	return readNormalizationArchiveWithRuntime(nil, path, useMmap)
}

func readNormalizationArchiveWithRuntime(rt *Runtime, path string, useMmap bool) (*normalizationArchive, error) {
	fsys := rt.fs()
	target, err := fsys.EvalSymlinks(rt.path(path))
	if err != nil {
		return nil, err
	}
	if _, isOS := fsys.(osFS); isOS {
		target, err = filepath.Abs(target)
		if err != nil {
			return nil, err
		}
	}
	info, err := fsys.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular archive", target)
	}
	digest := sha256.New()
	file, err := readParseWithDigest(rt, target, useMmap, digest)
	if err != nil {
		return nil, err
	}
	trunk, err := collectNormalizationHistory(file)
	if err != nil {
		return nil, err
	}
	return &normalizationArchive{
		rt: rt, path: target, before: info, originalDigest: [sha256.Size]byte(digest.Sum(nil)), file: file, trunk: trunk,
	}, nil
}

func collectNormalizationHistory(file *rcs.File) ([]datedTrunkRevision, error) {
	heads := make(map[string]*rcs.RevisionHead, len(file.RevisionHeads))
	for _, header := range file.RevisionHeads {
		id := header.Revision.String()
		parts := strings.Split(id, ".")
		if len(parts)%2 != 0 || !validNormalizationNumber(parts) || heads[id] != nil {
			return nil, fmt.Errorf("invalid or duplicate revision header %q", id)
		}
		heads[id] = header
	}
	contents := make(map[string]bool, len(file.RevisionContents))
	for _, content := range file.RevisionContents {
		id := content.Revision
		if heads[id] == nil || contents[id] {
			return nil, fmt.Errorf("missing header or duplicate text for revision %q", id)
		}
		contents[id] = true
	}

	var trunk []datedTrunkRevision
	var branches []string
	visited := make(map[string]bool, len(heads))
	visit := func(id string) (*rcs.RevisionHead, error) {
		header := heads[id]
		if header == nil || !contents[id] || visited[id] {
			return nil, fmt.Errorf("missing or repeated link to revision %q", id)
		}
		visited[id] = true
		for _, child := range header.Branches {
			id := child.String()
			if !strings.HasPrefix(id, header.Revision.String()+".") || strings.Count(id, ".") != strings.Count(header.Revision.String(), ".")+2 {
				return nil, fmt.Errorf("invalid branch link from %s to %s", header.Revision, child)
			}
			branches = append(branches, id)
		}
		return header, nil
	}
	for id := file.Head; id != ""; {
		if strings.Count(id, ".") != 1 {
			return nil, fmt.Errorf("invalid trunk revision %q", id)
		}
		header, err := visit(id)
		if err != nil {
			return nil, err
		}
		date, err := header.Date.DateTime()
		if err != nil {
			return nil, fmt.Errorf("invalid date on revision %s: %w", id, err)
		}
		if len(trunk) > 0 && !date.Before(trunk[len(trunk)-1].date) {
			return nil, fmt.Errorf("duplicate or out-of-order trunk timestamp at revision %s", id)
		}
		trunk = append(trunk, datedTrunkRevision{header: header, date: date})
		id = header.NextRevision.String()
	}
	for i := 0; i < len(branches); i++ {
		id := branches[i]
		header, err := visit(id)
		if err != nil {
			return nil, err
		}
		if next := header.NextRevision.String(); next != "" {
			branch := id[:strings.LastIndexByte(id, '.')+1]
			if !strings.HasPrefix(next, branch) || strings.Count(id, ".") != strings.Count(next, ".") {
				return nil, fmt.Errorf("invalid next link from %s to %s", id, next)
			}
			branches = append(branches, next)
		}
	}
	if len(visited) != len(heads) {
		return nil, fmt.Errorf("archive contains revisions unreachable from its head")
	}
	return trunk, nil
}

func validNormalizationNumber(parts []string) bool {
	for _, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

func normalizedRevisionNumber(slot int) string {
	return fmt.Sprintf("1.%d", slot)
}

func (a *normalizationArchive) normalize(dates []time.Time, dateSlots map[time.Time]int, pad bool) error {
	file := a.file
	numbers := make(map[string]string, len(file.RevisionHeads))
	majors := make(map[string]bool)
	trunkIDs := make(map[string]bool, len(a.trunk))
	for _, revision := range a.trunk {
		id := revision.header.Revision.String()
		trunkIDs[id] = true
		major, _, _ := strings.Cut(id, ".")
		majors[major] = true
		numbers[id] = normalizedRevisionNumber(dateSlots[revision.date])
	}
	for _, header := range file.RevisionHeads {
		id := header.Revision.String()
		if !trunkIDs[id] {
			parts := strings.SplitN(id, ".", 3)
			root := numbers[parts[0]+"."+parts[1]]
			if root == "" {
				return fmt.Errorf("missing trunk ancestor for %s", id)
			}
			numbers[id] = root + "." + parts[2]
		}
	}
	resolve := func(ref string) (string, error) {
		if ref == "" || numbers[ref] != "" {
			return numbers[ref], nil
		}
		parts := strings.Split(ref, ".")
		if !validNormalizationNumber(parts) {
			return "", fmt.Errorf("invalid revision reference %q", ref)
		}
		if len(parts) == 1 && len(majors) == 1 && majors[ref] {
			return "1", nil
		}
		magic := len(parts) >= 4 && len(parts)%2 == 0 && parts[len(parts)-2] == "0"
		if len(parts) >= 3 && (len(parts)%2 != 0 || magic) {
			base := strings.Join(parts[:2], ".")
			if root := numbers[base]; root != "" {
				return root + "." + strings.Join(parts[2:], "."), nil
			}
		}
		return "", fmt.Errorf("cannot map revision reference %q unambiguously", ref)
	}
	branch, err := resolve(file.Branch)
	if err != nil {
		return fmt.Errorf("default branch: %w", err)
	}
	file.Branch = branch
	for _, symbol := range file.Symbols {
		updated, err := resolve(symbol.Revision)
		if err != nil {
			return fmt.Errorf("symbol %s: %w", symbol.Name, err)
		}
		symbol.Revision = updated
	}
	for _, lock := range file.Locks {
		updated := numbers[lock.Revision]
		if updated == "" {
			return fmt.Errorf("lock for %s refers to unknown revision %q", lock.User, lock.Revision)
		}
		lock.Revision = updated
	}

	var branchHeaders []*rcs.RevisionHead
	var branchContents []*rcs.RevisionContent
	realText := make(map[string]*rcs.RevisionContent, len(a.trunk))
	for _, header := range file.RevisionHeads {
		id := header.Revision.String()
		header.Revision = rcs.Num(numbers[id])
		if !trunkIDs[id] {
			branchHeaders = append(branchHeaders, header)
		}
		header.NextRevision = rcs.Num(numbers[header.NextRevision.String()])
		for i, child := range header.Branches {
			header.Branches[i] = rcs.Num(numbers[child.String()])
		}
		for i, value := range header.Mergepoint {
			updated, err := resolve(value.Raw())
			if err != nil {
				return fmt.Errorf("mergepoint on revision %s: %w", id, err)
			}
			if _, quoted := value.(rcs.QuotedString); quoted {
				header.Mergepoint[i] = rcs.QuotedString(updated)
			} else {
				header.Mergepoint[i] = rcs.SimpleString(updated)
			}
		}
	}
	for _, content := range file.RevisionContents {
		id := content.Revision
		content.Revision = numbers[id]
		if trunkIDs[id] {
			realText[content.Revision] = content
		} else {
			branchContents = append(branchContents, content)
		}
	}

	var heads []*rcs.RevisionHead
	var contents []*rcs.RevisionContent
	if pad {
		heads, contents = padTrunkRevisions(dates, dateSlots, a.trunk, realText)
	} else {
		for _, revision := range a.trunk {
			heads = append(heads, revision.header)
			contents = append(contents, realText[revision.header.Revision.String()])
		}
	}
	file.Head = ""
	for i, header := range heads {
		header.NextRevision = ""
		if i+1 < len(heads) {
			header.NextRevision = heads[i+1].Revision
		}
	}
	if len(heads) != 0 {
		file.Head = heads[0].Revision.String()
	}
	file.RevisionHeads = append(heads, branchHeaders...)
	file.RevisionContents = append(contents, branchContents...)
	return nil
}

func padTrunkRevisions(dates []time.Time, slots map[time.Time]int, trunk []datedTrunkRevision, realText map[string]*rcs.RevisionContent) ([]*rcs.RevisionHead, []*rcs.RevisionContent) {
	heads := make([]*rcs.RevisionHead, len(dates))
	contents := make([]*rcs.RevisionContent, len(dates))
	for i := range dates {
		slot := len(dates) - 1 - i
		id := normalizedRevisionNumber(slot)
		heads[i] = &rcs.RevisionHead{
			Revision: rcs.Num(id), Date: rcs.DateTime(dates[slot].Format(rcs.DateFormat)),
			Author: "gorcs", State: "Exp",
		}
		contents[i] = &rcs.RevisionContent{Revision: id}
	}
	nextText := 0
	for _, revision := range trunk {
		position := len(dates) - 1 - slots[revision.date]
		head := revision.header
		content := realText[head.Revision.String()]
		text := content.Text
		content.Text = ""
		heads[position] = head
		contents[position] = content
		// The first slot after the next newer real revision takes this
		// original delta. Any remaining padding up to this one is a no-op.
		contents[nextText].Text = text
		nextText = position + 1
	}
	return heads, contents
}

func ReadParse(fn string, useMmap bool) (*rcs.File, error) {
	return readParseWithDigest(nil, fn, useMmap, nil)
}

func readParseWithDigest(rt *Runtime, fn string, useMmap bool, observed io.Writer) (*rcs.File, error) {
	// Pass &Runtime{FS: rt.fs()} directly because caller already resolved target path when reading.
	fileRT := rt
	if rt != nil && rt.Dir != "" {
		cp := *rt
		cp.Dir = ""
		fileRT = &cp
	}
	f, err := OpenFile(fn, useMmap, fileRT)
	if err != nil {
		return nil, fmt.Errorf("error with file %s: %w", fn, err)
	}
	_, _ = fmt.Fprintln(rt.stdout(), "Parsing: ", fn)
	var input io.Reader = f
	if observed != nil {
		input = io.TeeReader(f, observed)
	}
	r, err := rcs.ParseFile(input)
	if err == nil && observed != nil {
		// The parser can finish before EOF. Include any unread tail as well.
		_, err = io.Copy(io.Discard, input)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("error reading archive: %w", err)
	}
	return r, nil
}

func WriteFile(fn string, file *rcs.File) error {
	if err := replaceArchive(fn, []byte(file.String())); err != nil {
		return fmt.Errorf("error saving file: %s: %w", fn, err)
	}
	fmt.Printf("Wrote: %s\n", fn)
	return nil
}
