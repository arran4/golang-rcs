package diff

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
)

// Apply reads source lines and writes the edited lines in order. Input or output
// errors may leave a prefix of the result in the writer.
func (ed EdDiff) Apply(onto LineReader, into LineWriter) error {
	adds := make(map[int][]Add)
	var deletes []Delete

	for _, cmd := range ed {
		switch p := cmd.(type) {
		case nil:
			return fmt.Errorf("nil edit command")
		case *Add:
			if p == nil {
				return fmt.Errorf("nil addition")
			}
			cmd = *p
		case *Delete:
			if p == nil {
				return fmt.Errorf("nil deletion")
			}
			cmd = *p
		}
		switch c := cmd.(type) {
		case Add:
			if len(c.Lines) == 0 {
				continue
			}
			if c.LineStart < 0 {
				return fmt.Errorf("invalid addition start %d", c.LineStart)
			}
			adds[c.LineStart] = append(adds[c.LineStart], c)
		case Delete:
			if c[0] < 1 || c[1] < 1 || c[1]-1 > math.MaxInt-c[0] {
				return fmt.Errorf("invalid deletion %s", c)
			}
			deletes = append(deletes, c)
		}
	}

	slices.SortFunc(deletes, func(a, b Delete) int { return cmp.Compare(a[0], b[0]) })
	lastDeleted := 0
	for _, d := range deletes {
		if d[0] <= lastDeleted {
			return fmt.Errorf("overlapping deletion %s", d)
		}
		lastDeleted = d[0] + (d[1] - 1)
	}
	for start := range adds {
		i := sort.Search(len(deletes), func(i int) bool { return deletes[i][0] > start })
		if i != 0 {
			d := deletes[i-1]
			if start < d[0]+(d[1]-1) {
				return fmt.Errorf("addition after line %d starts inside deletion %s", start, d)
			}
		}
	}

	linesRead := 0
	for {
		// 1. Process Adds (insertions after current line)
		if cmds, ok := adds[linesRead]; ok {
			for _, cmd := range cmds {
				if _, err := cmd.Apply(onto, into); err != nil {
					return err
				}
			}
			delete(adds, linesRead)
		}

		// 2. Process Deletes (starting at next line)
		if len(deletes) != 0 && deletes[0][0]-1 == linesRead {
			n, err := deletes[0].Apply(onto, into)
			if err != nil {
				return err
			}
			linesRead += n
			deletes = deletes[1:]
			continue
		}

		// 3. Read/Write one line
		line, err := onto.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if err := into.WriteLine(line); err != nil {
			return err
		}
		linesRead++
	}

	if len(deletes) != 0 {
		return fmt.Errorf("deletion %s starts past end of source", deletes[0])
	}
	if len(adds) != 0 {
		return fmt.Errorf("addition starts past end of source")
	}
	return nil
}
