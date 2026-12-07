package vtprobe

import (
	"errors"
	"strings"
)

func frameComplete(p []byte) (bool, error) {
	if len(p) == 0 {
		return false, nil
	}
	if p[0] != 0x1b {
		return false, errors.New("reply does not start with ESC")
	}
	if len(p) == 1 {
		return false, nil
	}
	switch p[1] {
	case '[':
		for _, b := range p[2:] {
			if b >= 0x40 && b <= 0x7e {
				return true, nil
			}
			if b < 0x20 || b > 0x3f {
				return false, errors.New("invalid CSI parameter byte")
			}
		}
		return false, nil
	case 'P':
		for i := 2; i+1 < len(p); i++ {
			if p[i] == 0x1b && p[i+1] == '\\' {
				if i+2 == len(p) {
					return true, nil
				}
				return false, errors.New("bytes after DCS terminator")
			}
		}
		return false, nil
	default:
		return false, errors.New("reply is neither CSI nor DCS")
	}
}

func validXTVERSION(p []byte) bool {
	ok, err := frameComplete(p)
	return err == nil && ok && strings.HasPrefix(string(p), "\x1bP>|") && strings.HasSuffix(string(p), "\x1b\\")
}

func validDA(p []byte, introducer string) bool {
	ok, err := frameComplete(p)
	s := string(p)
	return err == nil && ok && strings.HasPrefix(s, "\x1b["+introducer) && strings.HasSuffix(s, "c")
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
