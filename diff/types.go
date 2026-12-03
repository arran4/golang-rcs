package diff

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

type EdDiff []EdDiffCommand

func (ed EdDiff) String() string {
	var sb strings.Builder
	for _, c := range ed {
		sb.WriteString(c.String())
		sb.WriteString("\n")
	}
	return sb.String()
}

// ParseEdDiff reads a line-oriented RCS edit script. An added line retains its
// literal bytes apart from the LF separator. Counts must be positive.
// Additions can start at line zero and deletions start at line one or later.
func ParseEdDiff(r io.Reader) (EdDiff, error) {
	reader := bufio.NewReader(r)
	var commands []EdDiffCommand

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("read edit command: %w", err)
			}
			if line == "" {
				return commands, nil
			}
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if line == "" {
			continue
		}

		var cmdType rune
		var start, count int

		header := strings.NewReader(strings.TrimRightFunc(line, unicode.IsSpace))
		if _, err := fmt.Fscanf(header, "%c%d %d", &cmdType, &start, &count); err != nil {
			return nil, fmt.Errorf("invalid command line %q: %w", line, err)
		}
		if header.Len() != 0 {
			return nil, fmt.Errorf("invalid command line %q: extra data after line count", line)
		}
		if count < 1 || start < 0 || (cmdType == 'd' && start == 0) {
			return nil, fmt.Errorf("invalid command line %q: invalid start or line count", line)
		}

		switch cmdType {
		case 'd':
			commands = append(commands, Delete{start, count})
		case 'a':
			var lines []string
			for i := 0; i < count; i++ {
				payload, err := reader.ReadString('\n')
				if errors.Is(err, io.EOF) {
					if payload == "" {
						err = io.ErrUnexpectedEOF
					} else {
						err = nil
					}
				}
				if err != nil {
					return nil, fmt.Errorf("read add lines for command %s: %w", line, err)
				}
				lines = append(lines, strings.TrimSuffix(payload, "\n"))
			}
			commands = append(commands, Add{Lines: lines, LineStart: start})
		default:
			return nil, fmt.Errorf("unknown command type: %c", cmdType)
		}
	}
}

var _ fmt.Stringer = (EdDiff)(nil)

func (ed EdDiff) Apply(onto LineReader, into LineWriter) error {
	adds := make(map[int][]Add)
	dels := make(map[int]Delete)

	for _, cmd := range ed {
		switch c := cmd.(type) {
		case Add:
			adds[c.LineStart] = append(adds[c.LineStart], c)
		case Delete:
			dels[c.StartLine()] = c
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
		if cmd, ok := dels[linesRead+1]; ok {
			n, err := cmd.Apply(onto, into)
			if err != nil {
				return err
			}
			linesRead += n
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

	return nil
}

type EdDiffCommand interface {
	fmt.Stringer
	StartLine() int
	Apply(onto LineReader, into LineWriter) (int, error)
}

type LineReader interface {
	ReadLine() (string, error)
}

type LineWriter interface {
	WriteLine(line string) error
}

type Delete [2]int

func (d Delete) StartLine() int {
	return d[0]
}

func (d Delete) String() string {
	return fmt.Sprintf("d%d %d", d[0], d[1])
}

func (d Delete) Apply(onto LineReader, into LineWriter) (int, error) {
	for i := 0; i < d[1]; i++ {
		_, err := onto.ReadLine()
		if err != nil {
			return 0, err
		}
	}
	return d[1], nil
}

var _ EdDiffCommand = Delete{}

type Add struct {
	Lines     []string
	LineStart int
}

func (a Add) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "a%d %d\n", a.LineStart, len(a.Lines))
	for i, l := range a.Lines {
		sb.WriteString(l)
		if i < len(a.Lines)-1 {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func (a Add) StartLine() int {
	return a.LineStart
}

func (a Add) Apply(onto LineReader, into LineWriter) (int, error) {
	for _, line := range a.Lines {
		err := into.WriteLine(line)
		if err != nil {
			return 0, err
		}
	}
	return 0, nil
}

var _ EdDiffCommand = Add{}
