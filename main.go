// Veilpipe projects JSON Lines records onto an explicit set of scalar fields.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

const maxLine = 1 << 20

// Decode through tokens so duplicate keys cannot silently change the meaning
// of a record. This also validates objects inside discarded branches.
func value(d *json.Decoder, depth int) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	// Count containers, including the root object, even when the last is empty.
	if _, container := token.(json.Delim); container && depth >= 64 {
		return nil, errors.New("too deep")
	}
	switch token {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid key")
			}
			if _, exists := m[name]; exists {
				return nil, errors.New("duplicate key")
			}
			item, err := value(d, depth+1)
			if err != nil {
				return nil, err
			}
			m[name] = item
		}
		_, err = d.Token()
		return m, err
	case json.Delim('['):
		for d.More() {
			if _, err := value(d, depth+1); err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return json.Delim('['), err // arrays are never eligible for output
	default:
		return token, nil
	}
}

func project(line []byte, fields []string, requireAll bool) (map[string]any, error) {
	if !utf8.Valid(line) {
		return nil, errors.New("invalid encoding")
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	v, err := value(d, 0)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("object required")
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errors.New("trailing input")
	}
	out := map[string]any{}
fieldLoop:
	for _, path := range fields {
		var cur any = root
		for _, k := range strings.Split(path, ".") {
			obj, ok := cur.(map[string]any)
			if !ok {
				return nil, errors.New("invalid parent")
			}
			cur, ok = obj[k]
			if !ok {
				if requireAll {
					return nil, errors.New("missing field")
				}
				continue fieldLoop
			}
		}
		switch cur.(type) {
		case string, json.Number, bool, nil:
			out[path] = cur
		default:
			return nil, errors.New("expected scalar")
		}
	}
	return out, nil
}

func run(in io.Reader, out, diag io.Writer, args []string) int {
	flags := flag.NewFlagSet("veilpipe", flag.ContinueOnError)
	flags.SetOutput(diag)
	keep := flags.String("keep", "", "comma-separated paths, e.g. service,http.status")
	requireAll := flags.Bool("require-all", false, "reject records missing any selected path (null counts as present)")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	fields := strings.Split(*keep, ",")
	for _, name := range fields {
		for _, part := range strings.Split(name, ".") {
			if part == "" || part != strings.TrimSpace(part) {
				flags.Usage()
				return 2
			}
		}
	}
	s := bufio.NewScanner(in)
	s.Buffer(make([]byte, 64*1024), maxLine+2)
	enc := json.NewEncoder(out)
	passed, rejected := 0, 0
	for s.Scan() {
		if len(s.Bytes()) > maxLine {
			fmt.Fprintln(diag, "record too large")
			return 2
		}
		row, err := project(s.Bytes(), fields, *requireAll)
		if err != nil {
			rejected++
			continue
		}
		if err = enc.Encode(row); err != nil {
			fmt.Fprintln(diag, "output failed")
			return 2
		}
		passed++
	}
	if s.Err() != nil {
		fmt.Fprintln(diag, "input failed or record too large")
		return 2
	}
	fmt.Fprintf(diag, "emitted=%d rejected=%d\n", passed, rejected)
	if rejected > 0 {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Stdin, os.Stdout, os.Stderr, os.Args[1:])) }
