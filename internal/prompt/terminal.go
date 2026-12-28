package prompt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/term"
)

var (
	ErrBack        = errors.New("back requested")
	ErrInterrupted = errors.New("input interrupted")
)

// ReadLine reads an editable terminal line.
//
// masked=true displays asterisks instead of the actual input.
// initial pre-populates the field so the user can edit the suggested value.
//
// Ctrl+Q returns ErrBack.
// Ctrl+C returns ErrInterrupted.
// Ctrl+U clears the current input.
func ReadLine(
	message string,
	masked bool,
	initial string,
	in *os.File,
	out io.Writer,
) (line string, retErr error) {
	if in == nil {
		return "", fmt.Errorf("terminal input is unavailable")
	}

	fd := int(in.Fd())

	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("interactive input requires a terminal")
	}

	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", fmt.Errorf("enable terminal input mode: %w", err)
	}

	defer func() {
		if err := term.Restore(fd, state); err != nil && retErr == nil {
			retErr = fmt.Errorf("restore terminal state: %w", err)
		}

		_, _ = io.WriteString(out, "\r\n")
	}()

	if _, err := fmt.Fprint(out, message); err != nil {
		return "", err
	}

	buffer := []byte(initial)

	if masked {
		for range buffer {
			if _, err := io.WriteString(out, "*"); err != nil {
				return "", err
			}
		}
	} else {
		if _, err := io.WriteString(out, initial); err != nil {
			return "", err
		}
	}

	escapeState := 0

	for {
		var input [1]byte

		n, err := in.Read(input[:])
		if err != nil {
			return "", fmt.Errorf("read terminal input: %w", err)
		}

		if n == 0 {
			continue
		}

		char := input[0]

		// Ignore terminal escape sequences such as arrow keys.
		if escapeState == 1 {
			if char == '[' {
				escapeState = 2
			} else {
				escapeState = 0
			}
			continue
		}

		if escapeState == 2 {
			if char >= 0x40 && char <= 0x7e {
				escapeState = 0
			}
			continue
		}

		if char == 0x1b {
			escapeState = 1
			continue
		}

		switch char {
		case 0x11: // Ctrl+Q
			return "", ErrBack

		case 0x03: // Ctrl+C
			return "", ErrInterrupted

		case 0x04: // Ctrl+D
			if len(buffer) == 0 {
				return "", io.EOF
			}
			continue

		case '\r', '\n':
			return string(buffer), nil

		case 0x08, 0x7f: // Backspace
			if len(buffer) == 0 {
				continue
			}

			_, size := utf8.DecodeLastRune(buffer)
			if size <= 0 {
				size = 1
			}

			buffer = buffer[:len(buffer)-size]

			_, _ = io.WriteString(out, "\b \b")
			continue

		case 0x15: // Ctrl+U
			for len(buffer) > 0 {
				_, size := utf8.DecodeLastRune(buffer)
				if size <= 0 {
					size = 1
				}
				buffer = buffer[:len(buffer)-size]
				_, _ = io.WriteString(out, "\b \b")
			}
			continue
		}

		// Ignore control characters.
		if char < 0x20 || char == 0x7f {
			continue
		}

		// Tokens and API keys are ASCII-compatible. Only accept
		// printable ASCII characters during masked input.
		if masked && (char < 0x21 || char > 0x7e) {
			continue
		}

		buffer = append(buffer, char)

		if masked {
			_, _ = io.WriteString(out, "*")
		} else {
			_, _ = out.Write([]byte{char})
		}
	}
}
