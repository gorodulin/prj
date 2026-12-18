package format

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestIndent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"scalar", `42`, `42`},
		{"empty object", `{}`, `{}`},
		{"empty array", `[]`, `[]`},
		{"flat array stays inline", `["a","b",1,true,null]`, `["a", "b", 1, true, null]`},
		{
			name: "object with tags",
			in:   `{"id":"p1","tags":["go","cli"],"local":true}`,
			want: "{\n  \"id\": \"p1\",\n  \"tags\": [\"go\", \"cli\"],\n  \"local\": true\n}",
		},
		{
			name: "array of objects is expanded",
			in:   `[{"a":1},{"b":{}}]`,
			want: "[\n  {\n    \"a\": 1\n  },\n  {\n    \"b\": {}\n  }\n]",
		},
		{
			name: "array of arrays is expanded, inner ones inline",
			in:   `[[1,2],[]]`,
			want: "[\n  [1, 2],\n  []\n]",
		},
		{
			name: "punctuation inside strings is left alone",
			in:   `{"t":"a,b:[c]{d}","tags":["x,y","q\"]\\"]}`,
			want: "{\n  \"t\": \"a,b:[c]{d}\",\n  \"tags\": [\"x,y\", \"q\\\"]\\\\\"]\n}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(Indent([]byte(tt.in)))
			if got != tt.want {
				t.Errorf("Indent(%s)\n got: %s\nwant: %s", tt.in, got, tt.want)
			}
			var back bytes.Buffer
			if err := json.Compact(&back, []byte(got)); err != nil {
				t.Fatalf("output is not valid JSON: %v", err)
			}
			if back.String() != tt.in {
				t.Errorf("content changed: %s, want %s", back.String(), tt.in)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	v := map[string]any{"tags": []string{"a", "<b>"}}
	if err := WriteJSON(&buf, v); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	want := "{\n  \"tags\": [\"a\", \"\\u003cb\\u003e\"]\n}\n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}
