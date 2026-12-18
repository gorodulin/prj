package format

import (
	"bytes"
	"encoding/json"
	"io"
)

// WriteJSON writes v to w as indented JSON followed by a newline. Arrays
// that hold no objects or arrays, such as tag lists, stay on one line.
func WriteJSON(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(Indent(data), '\n'))
	return err
}

// Indent re-indents the compact JSON src, as json.Marshal produces it, two
// spaces per level. An array of scalars is kept on one line: ["a", "b"].
func Indent(src []byte) []byte {
	var b bytes.Buffer
	depth := 0
	newline := func() {
		b.WriteByte('\n')
		b.Write(bytes.Repeat([]byte("  "), depth))
	}
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '"':
			end := stringEnd(src, i)
			b.Write(src[i:end])
			i = end - 1
		case '[', '{':
			if end := flatArrayEnd(src, i); end > 0 {
				writeFlat(&b, src[i:end])
				i = end - 1
				break
			}
			if src[i+1] == '}' { // empty object; an empty array is flat
				b.WriteString("{}")
				i++
				break
			}
			b.WriteByte(c)
			depth++
			newline()
		case ']', '}':
			depth--
			newline()
			b.WriteByte(c)
		case ',':
			b.WriteByte(',')
			newline()
		case ':':
			b.WriteString(": ")
		default:
			b.WriteByte(c)
		}
	}
	return b.Bytes()
}

// stringEnd returns the index just past the JSON string that starts at
// src[i], skipping escaped characters.
func stringEnd(src []byte, i int) int {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case '"':
			return j + 1
		}
	}
	return len(src)
}

// flatArrayEnd returns the index just past the array that starts at src[i]
// if it holds no objects or arrays, and 0 otherwise.
func flatArrayEnd(src []byte, i int) int {
	if src[i] != '[' {
		return 0
	}
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '"':
			j = stringEnd(src, j) - 1
		case '[', '{':
			return 0
		case ']':
			return j + 1
		}
	}
	return 0
}

// writeFlat writes a flat array with a space after each separating comma.
func writeFlat(b *bytes.Buffer, arr []byte) {
	for j := 0; j < len(arr); j++ {
		if arr[j] == '"' {
			end := stringEnd(arr, j)
			b.Write(arr[j:end])
			j = end - 1
			continue
		}
		b.WriteByte(arr[j])
		if arr[j] == ',' {
			b.WriteByte(' ')
		}
	}
}
