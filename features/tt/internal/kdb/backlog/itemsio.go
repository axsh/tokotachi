package backlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// utf8BOM is stripped from every JSON file read (Python "utf-8-sig").
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// ParseRecords decodes a JSON array of record objects. Empty input yields no
// records; a "local_id" member is ignored. source is used in error messages only.
func ParseRecords(raw []byte, source string) ([]Record, error) {
	objs, err := parseRawObjects(raw, source)
	if err != nil {
		return nil, err
	}
	recs := make([]Record, 0, len(objs))
	for _, m := range objs {
		r, err := NormRecord(m)
		if err != nil {
			return nil, bizErr("%s: %v", source, err)
		}
		recs = append(recs, r)
	}
	return recs, nil
}

// ParseRecordObject decodes exactly one JSON object (numbers kept as json.Number).
func ParseRecordObject(raw []byte, source string) (map[string]any, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, utf8BOM))
	if len(raw) == 0 {
		return nil, bizErr("%s must contain a single JSON object", source)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, bizErr("invalid JSON in %s: %v", source, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bizErr("invalid JSON in %s: trailing data after top-level value", source)
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, bizErr("%s must contain a single JSON object", source)
	}
	return m, nil
}

// readRawInput reads a file ("-" for stdin) without interpreting it.
func readRawInput(path string) ([]byte, error) {
	var raw []byte
	var err error
	if path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, bizErr("read %s: %v", path, err)
	}
	return raw, nil
}

// parseRawObjects decodes a JSON array of objects (numbers kept as json.Number).
// Empty input yields no objects.
func parseRawObjects(raw []byte, source string) ([]map[string]any, error) {
	raw = bytes.TrimPrefix(raw, utf8BOM)
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return []map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data any
	if err := dec.Decode(&data); err != nil {
		return nil, bizErr("invalid JSON in %s: %v", source, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bizErr("invalid JSON in %s: trailing data after top-level value", source)
	}
	arr, ok := data.([]any)
	if !ok {
		return nil, bizErr("%s must contain a JSON array", source)
	}
	objs := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			return nil, bizErr("%s: array element is not an object", source)
		}
		objs = append(objs, m)
	}
	return objs, nil
}

// ReadRecords reads a JSON array file. A missing or empty file yields no
// records; path "-" reads stdin.
func ReadRecords(path string) ([]Record, error) {
	var raw []byte
	var err error
	if path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
		if os.IsNotExist(err) {
			return []Record{}, nil
		}
	}
	if err != nil {
		return nil, bizErr("read %s: %v", path, err)
	}
	return ParseRecords(raw, path)
}

// WriteRecords writes records in the canonical pretty-printed array form,
// creating parent directories as needed.
func WriteRecords(path string, recs []Record) error {
	return writeFileBytes(path, CanonicalRecordArrayBytes(recs))
}

func writeFileBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return bizErr("create directory for %s: %v", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return bizErr("write %s: %v", path, err)
	}
	return nil
}

// CanonicalRecordBytes renders one record exactly like Python
// json.dumps(record, ensure_ascii=False, indent=2) + "\n" (UTF-8). The bytes are
// the content of a corpus file and are hashed into the content hash, so the form
// must stay stable.
func CanonicalRecordBytes(r Record) []byte {
	var b strings.Builder
	writeRecordObject(&b, r, "")
	b.WriteString("\n")
	return []byte(b.String())
}

// CanonicalRecordArrayBytes renders records as an array in the same style
// ("[]\n" when empty).
func CanonicalRecordArrayBytes(recs []Record) []byte {
	var b strings.Builder
	if len(recs) == 0 {
		b.WriteString("[]\n")
		return []byte(b.String())
	}
	b.WriteString("[\n")
	for i, r := range recs {
		writeRecordObject(&b, r, "  ")
		if i < len(recs)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("]\n")
	return []byte(b.String())
}

// writeRecordObject writes one record as an indented JSON object. base is the
// indentation of the braces; members are indented by two more spaces.
func writeRecordObject(b *strings.Builder, r Record, base string) {
	vals := recordValues(r)
	b.WriteString(base + "{\n")
	for j, col := range RecordColumns {
		b.WriteString(base + "  ")
		writePyString(b, col)
		b.WriteString(": ")
		if col == "state_date" && r.StateDate == nil {
			b.WriteString("null")
		} else {
			writePyString(b, vals[j])
		}
		if j < len(RecordColumns)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(base + "}")
}

// CompactRecordArrayBytes renders records as one compact JSON line (dump format).
func CompactRecordArrayBytes(recs []Record) ([]byte, error) {
	if recs == nil {
		recs = []Record{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(recs); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// recordValues returns column values in RecordColumns order (state_date as "" when nil).
func recordValues(r Record) []string {
	sd := ""
	if r.StateDate != nil {
		sd = *r.StateDate
	}
	return []string{
		r.Phase, r.Branch, r.FileName, r.Slug, r.Title, r.State, sd, r.Kind,
		r.AskTo, r.Due, r.Origin, r.Decision, r.Problem, r.CurrentHandling, r.Options,
		r.Questions, r.AfterDecision, r.History, r.CreatedAt, r.UpdatedAt, r.UUID,
	}
}

// writePyString writes s as a JSON string using Python's ensure_ascii=False
// escaping rules: only quote, backslash and control characters are escaped.
func writePyString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20:
			fmt.Fprintf(b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
}
