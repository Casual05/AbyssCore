package main

import (
	"bufio"
	"bytes"
	"io"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

var controlSequences = regexp.MustCompile("\x1b(?:\\][^\x07\x1b]*(?:\x07|\x1b\\\\|$)|\\[[0-?]*[ -/]*[@-~]|[ -/]*[@-~])|[\x00-\x08\x0b-\x1f\x7f]")
var sgr = regexp.MustCompile("^\x1b\\[[0-9;]*m$")

func terminalLine(raw, state string) (string, string, string) {
	if state == "" && !strings.ContainsAny(raw, "\x1b\r\b\x00\x07") {
		return raw, "", ""
	}
	var plain, styled strings.Builder
	styled.WriteString(state)
	last := 0
	for _, pos := range controlSequences.FindAllStringIndex(raw, -1) {
		text, seq := raw[last:pos[0]], raw[pos[0]:pos[1]]
		plain.WriteString(text)
		styled.WriteString(text)
		if len(seq) < 128 && sgr.MatchString(seq) {
			styled.WriteString(seq)
			if seq == "\x1b[m" || seq == "\x1b[0m" {
				state = ""
			} else {
				if len(state) > 256 {
					state = ""
				}
				state += seq
			}
		}
		last = pos[1]
	}
	plain.WriteString(raw[last:])
	styled.WriteString(raw[last:])
	ansi := styled.String()
	if ansi == plain.String() {
		ansi = ""
	}
	return plain.String(), ansi, state
}

// Decode individual lines: the game, Lua plugins and SteamCMD can use
// different encodings within a single session.
func logText(raw string) string {
	raw = strings.TrimPrefix(raw, "\uFEFF")
	if utf8.ValidString(raw) {
		return raw
	}
	b := []byte(raw)
	out := make([]uint16, len(b))
	const strict = 8 // MB_ERR_INVALID_CHARS
	for _, cp := range []uint32{54936, 936} {
		n, err := windows.MultiByteToWideChar(cp, strict, &b[0], int32(len(b)), &out[0], int32(len(out)))
		if err == nil && n > 0 {
			return string(utf16.Decode(out[:n]))
		}
	}
	return strings.ToValidUTF8(raw, "�")
}

// A pipe read can end in the middle of a multibyte character. Discard
// oversized records as a unit and keep draining the child process.
func readConsole(rd io.Reader, emit func(string)) {
	r := bufio.NewReaderSize(rd, 64<<10)
	var line bytes.Buffer
	skip := false
	for {
		part, more, err := r.ReadLine()
		if !skip && line.Len()+len(part) > 2<<20 {
			skip = true
		}
		if !skip {
			line.Write(part)
		}
		if !more || err != nil {
			if skip {
				emit("[超长日志行已跳过]")
			} else if line.Len() > 0 {
				emit(line.String())
			}
			line.Reset()
			skip = false
		}
		if err != nil {
			return
		}
	}
}
