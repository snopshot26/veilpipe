package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func TestProjection(t *testing.T) {
	var out, diag bytes.Buffer
	in := `{"a":{"b":9007199254740993,"name":"hidden"},"c":null,"d":false,"a.b":0}
{"extra":true}
`
	if run(strings.NewReader(in), &out, &diag, []string{"-keep", "a.b,c,d"}) != 0 || out.String() != `{"a.b":9007199254740993,"c":null,"d":false}
{}
` {
		t.Fatal(out.String(), diag.String())
	}
}
func TestRejected(t *testing.T) {
	for _, s := range []string{`{"a":"hidden","a":1}`, `{"a":{"name":"hidden"}}`, `{"a":[1]}`, `[]`, `{}{}`, `{"z":[{"b":1,"b":2}]}`, "hidden", "\xff", strings.Repeat("[", 70) + strings.Repeat("]", 70)} {
		var out, diag bytes.Buffer
		code := run(strings.NewReader(s+"\n{}"), &out, &diag, []string{"-keep", "a"})
		if code != 1 || out.String() != "{}\n" || diag.String() != "emitted=1 rejected=1\n" {
			t.Errorf("unexpected result %d %s %s", code, out.String(), diag.String())
		}
	}
}
func TestLimits(t *testing.T) {
	for _, args := range [][]string{nil, {"-keep", "a..b"}, {"-keep", "a"}} {
		if run(strings.NewReader(strings.Repeat("x", maxLine+1)), io.Discard, io.Discard, args) != 2 {
			t.Fatal(args)
		}
	}
}
func TestExample(t *testing.T) {
	in, err := os.Open("examples/events.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	expected, err := os.ReadFile("examples/output.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if run(in, &out, io.Discard, []string{"-keep", "service,http.status,duration_ms"}) != 0 || !bytes.Equal(out.Bytes(), expected) {
		t.Fatal(out.String())
	}
}

func TestRequireAll(t *testing.T) {
	const input = `{"service":"orders","http":{}}
{"service":"web","http":{"status":null}}
`
	for _, tc := range []struct {
		name            string
		args            []string
		code            int
		output, summary string
	}{
		{"default", []string{"-keep", "service,http.status"}, 0,
			`{"service":"orders"}
{"http.status":null,"service":"web"}
`, "emitted=2 rejected=0\n"},
		{"required", []string{"-require-all", "-keep", "service,http.status"}, 1,
			`{"http.status":null,"service":"web"}
`, "emitted=1 rejected=1\n"},
		{"repeated path", []string{"-keep", "service,service,http.status", "-require-all"}, 1,
			`{"http.status":null,"service":"web"}
`, "emitted=1 rejected=1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			code := run(strings.NewReader(input), &out, &diag, tc.args)
			if code != tc.code || out.String() != tc.output || diag.String() != tc.summary {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diag.String())
			}
		})
	}
}

func TestGoTestEvents(t *testing.T) {
	const events = `{"Action":"start","Package":"example"}
{"Action":"run","Package":"example","Test":"TestProjection"}
`
	for _, tc := range []struct {
		args   []string
		code   int
		output string
	}{
		{[]string{"-require-all", "-keep", "Action"}, 0, `{"Action":"start"}
{"Action":"run"}
`},
		{[]string{"-keep", "action"}, 0, "{}\n{}\n"},
		{[]string{"-require-all", "-keep", "action"}, 1, ""},
		{[]string{"-require-all", "-keep", "Action,Test"}, 1, `{"Action":"run","Test":"TestProjection"}
`},
	} {
		var out bytes.Buffer
		code := run(strings.NewReader(events), &out, io.Discard, tc.args)
		if code != tc.code || out.String() != tc.output {
			t.Errorf("%v: exit %d, stdout %q", tc.args, code, out.String())
		}
	}
}

func TestRequireAllNestedFields(t *testing.T) {
	const input = `{"private":"hidden","a.b":1}
{"a":null}
{"a":{"b":[]}}
{"a":{"b":false}}
`
	var out, diag bytes.Buffer
	code := run(strings.NewReader(input), &out, &diag, []string{"-require-all", "-keep", "a.b"})
	if code != 1 || out.String() != "{\"a.b\":false}\n" || diag.String() != "emitted=1 rejected=3\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
}

func TestContainerDepthLimit(t *testing.T) {
	for _, inner := range []string{"", "0"} {
		for _, n := range []int{63, 64} {
			data := `{"items":` + strings.Repeat("[", n) + inner + strings.Repeat("]", n) + "}"
			_, err := project([]byte(data), []string{"service"}, false)
			if (err != nil) != (n == 64) {
				t.Fatalf("%d nested arrays, inner %q: %v", n, inner, err)
			}
		}
	}
}
