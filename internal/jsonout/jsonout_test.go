package jsonout

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

type payload struct {
	Items []string `json:"items"`
	Ptr   *int     `json:"ptr"`
	Text  string   `json:"text"`
}

func TestEnvelopeBytes(t *testing.T) {
	var b bytes.Buffer
	v := Ok(payload{Items: []string{}, Text: "<a> & b"}, nil)
	if err := Write(&b, v); err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema": 1,
  "data": {
    "items": [],
    "ptr": null,
    "text": "<a> & b"
  },
  "warnings": []
}
`
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestWriteLeavesHTMLRaw(t *testing.T) {
	m, _ := json.Marshal("<now> & then")
	if !strings.Contains(string(m), `\u003c`) || !strings.Contains(string(m), `\u0026`) {
		t.Fatalf("json.Marshal changed: %s", m)
	}
	var b bytes.Buffer
	if err := Write(&b, "<now> & then"); err != nil {
		t.Fatal(err)
	}
	if b.String() != "\"<now> & then\"\n" {
		t.Errorf("Write = %q", b.String())
	}
}

func TestEscape(t *testing.T) {
	var b bytes.Buffer
	data := map[string]string{"k\x1b": "v\x1b\nline"}
	if err := Write(&b, Ok(data, []string{"w\x1b"})); err != nil {
		t.Fatal(err)
	}
	got, err := Escape(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(got) {
		t.Fatalf("invalid: %s", got)
	}
	want := `{
  "schema": 1,
  "data": {
    "k\\x1b": "v\\x1b\nline"
  },
  "warnings": [
    "w\\x1b"
  ]
}
`
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEscapeRejectsInvalidJSON(t *testing.T) {
	if _, err := Escape([]byte(`{"a":`)); err == nil {
		t.Error("want an error")
	}
}

func TestFail(t *testing.T) {
	f := Fail(errs.New("NotFound", "gone"))
	if f.Schema != 1 || f.Error.Kind != "NotFound" || f.Error.Message != "gone" {
		t.Errorf("%+v", f)
	}
	f = Fail(errors.New("plain"))
	if f.Error.Kind != "Internal" || f.Error.Message != "plain" {
		t.Errorf("%+v", f)
	}
}

func TestUsageFailureTrims(t *testing.T) {
	f := UsageFailure("usage: x\n\n")
	if f.Error.Kind != "Usage" || f.Error.Message != "usage: x" {
		t.Errorf("%+v", f)
	}
}

func TestWriteKeepsInvalidBytesAndSeparatorsAsCharacters(t *testing.T) {
	var b strings.Builder
	v := map[string]string{
		"a": "x\xffy",
		"b": "p\u2028q\u2029r",
		"c": `\ufffd`,
		"d": "ok \ufffd",
	}
	if err := Write(&b, v); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": \"x\ufffdy\",\n  \"b\": \"p\u2028q\u2029r\",\n  \"c\": \"\\\\ufffd\",\n  \"d\": \"ok \ufffd\"\n}\n"
	if b.String() != want {
		t.Errorf("got %q\nwant %q", b.String(), want)
	}
}
