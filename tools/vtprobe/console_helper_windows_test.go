//go:build windows

package vtprobe

import (
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

type helperInput struct {
	b   byte
	err error
}

func writeResult(id string, status byte, payload []byte) {
	if len(payload) > 0xffff {
		id, status, payload = "fatal", 'E', []byte("result payload too large")
	}
	_, _ = fmt.Fprintf(os.Stdout, "RESULT %s %c %04x%s", id, status, len(payload), hex.EncodeToString(payload))
}

func runConsoleHelper() int {
	input, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE)
	if err != nil {
		return helperError(err)
	}
	output, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if err != nil {
		return helperError(err)
	}
	var oldInput uint32
	if err := windows.GetConsoleMode(input, &oldInput); err != nil {
		return helperError(err)
	}
	if err := windows.SetConsoleMode(input, windows.ENABLE_VIRTUAL_TERMINAL_INPUT); err != nil {
		return helperError(err)
	}
	defer windows.SetConsoleMode(input, oldInput)
	var oldOutput uint32
	if err := windows.GetConsoleMode(output, &oldOutput); err != nil {
		return helperError(err)
	}
	if err := windows.SetConsoleMode(output, oldOutput|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return helperError(err)
	}
	defer windows.SetConsoleMode(output, oldOutput)
	cols, rows, err := consoleSize(output)
	if err != nil {
		return helperError(err)
	}
	_, _ = fmt.Fprintf(os.Stdout, "READY %d %d", cols, rows)
	events := make(chan helperInput, 32)
	go func() {
		buf := make([]byte, 1)
		for {
			n, err := os.Stdin.Read(buf)
			if n == 1 {
				events <- helperInput{b: buf[0]}
			}
			if err != nil {
				events <- helperInput{err: err}
				return
			}
		}
	}()
	var command []byte
	var reply []byte
	var timeout <-chan time.Time
	var queryID string
	var replyOverflow bool
	for {
		select {
		case event := <-events:
			if event.err != nil {
				return helperError(event.err)
			}
			if timeout != nil {
				if len(reply) < 4096 {
					reply = append(reply, event.b)
				} else {
					replyOverflow = true
				}
				if replyOverflow {
					continue
				}
				complete, err := frameComplete(reply)
				if err != nil {
					writeResult(queryID, 'N', []byte(fmt.Sprintf("%s; input=%x", err, reply)))
					reply, timeout = nil, nil
				} else if complete {
					writeResult(queryID, 'R', reply)
					reply, timeout = nil, nil
				}
				continue
			}
			if event.b != '\n' && event.b != '\r' {
				command = append(command, event.b)
				continue
			}
			line := string(command)
			command = command[:0]
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			switch fields[0] {
			case "QUERY":
				if len(fields) != 3 {
					return helperError(fmt.Errorf("QUERY needs an ID and hex"))
				}
				query, err := hex.DecodeString(fields[2])
				if err != nil {
					return helperError(err)
				}
				queryID = fields[1]
				reply = make([]byte, 0, 64)
				replyOverflow = false
				timeout = time.After(2 * time.Second)
				if _, err := os.Stdout.Write(query); err != nil {
					return helperError(err)
				}
			case "ECHO":
				if len(fields) != 2 {
					return helperError(fmt.Errorf("ECHO needs a marker"))
				}
				_, _ = fmt.Fprintf(os.Stdout, "BARRIER %s", fields[1])
			case "WAIT_SIZE":
				if len(fields) != 4 {
					return helperError(fmt.Errorf("WAIT_SIZE needs an ID, columns and rows"))
				}
				wantCols, err1 := strconv.Atoi(fields[2])
				wantRows, err2 := strconv.Atoi(fields[3])
				if err1 != nil || err2 != nil {
					return helperError(fmt.Errorf("WAIT_SIZE invalid number"))
				}
				deadline := time.Now().Add(3 * time.Second)
				for {
					cols, rows, err := consoleSize(output)
					if err != nil {
						return helperError(err)
					}
					if cols == wantCols && rows == wantRows {
						writeResult(fields[1], 'S', []byte(fmt.Sprintf("%d %d", cols, rows)))
						break
					}
					if time.Now().After(deadline) {
						writeResult(fields[1], 'T', []byte(fmt.Sprintf("%d %d", cols, rows)))
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
			case "PRINT":
				if len(fields) != 3 {
					return helperError(fmt.Errorf("PRINT needs an ID and hex"))
				}
				data, err := hex.DecodeString(fields[2])
				if err != nil {
					return helperError(err)
				}
				if _, err := os.Stdout.Write(data); err != nil {
					return helperError(err)
				}
				writeResult(fields[1], 'P', nil)
			case "EXIT":
				return 0
			default:
				return helperError(fmt.Errorf("unknown helper command %q", fields[0]))
			}
		case <-timeout:
			if replyOverflow {
				writeResult(queryID, 'N', []byte("reply exceeds 4096 bytes"))
			} else {
				writeResult(queryID, 'N', []byte(fmt.Sprintf("timeout after %x", reply)))
			}
			reply, timeout = nil, nil
		}
	}
}

func consoleSize(output windows.Handle) (int, int, error) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(output, &info); err != nil {
		return 0, 0, err
	}
	return int(info.Window.Right-info.Window.Left) + 1, int(info.Window.Bottom-info.Window.Top) + 1, nil
}

func helperError(err error) int {
	writeResult("fatal", 'E', []byte(err.Error()))
	return 2
}
