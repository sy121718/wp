package database

import (
	"slices"
	"testing"
)

func TestTextArrayRoundTrip(t *testing.T) {
	in := TextArray{"vip", `say "hi"`, `a\b`, ""}
	raw, err := in.Value()
	if err != nil {
		t.Fatalf("Value: %v", err)
	}
	got, err := DecodeTextArray(raw.(string))
	if err != nil {
		t.Fatalf("DecodeTextArray: %v", err)
	}
	if !slices.Equal(got, in) {
		t.Fatalf("roundtrip = %#v, want %#v", got, in)
	}
}

func TestTextArrayScan(t *testing.T) {
	var a TextArray
	if err := a.Scan(nil); err != nil || len(a) != 0 {
		t.Fatalf("Scan(nil) = %v, %#v", err, a)
	}
	if err := a.Scan([]byte(`{"a","b"}`)); err != nil || !slices.Equal(a, TextArray{"a", "b"}) {
		t.Fatalf("Scan([]byte) = %v, %#v", err, a)
	}
	if err := a.Scan(42); err == nil {
		t.Fatal("Scan(42) 应报错")
	}
	if _, err := DecodeTextArray(`{"unterminated}`); err == nil {
		t.Fatal("未闭合引号应报错")
	}
}
