package shared_test

import (
	"strings"
	"testing"
	"time"

	"mosaic/domain/shared"
)

func TestNewIDFormatAndMonotonicity(t *testing.T) {
	id1 := shared.NewID(shared.PrefixMission)
	id2 := shared.NewID(shared.PrefixMission)

	if !strings.HasPrefix(id1, "msn_") || len(id1) != len("msn_")+26 {
		t.Fatalf("unexpected ID format: %q", id1)
	}
	if id1 >= id2 {
		t.Fatalf("expected monotonic ordering: id1=%q id2=%q", id1, id2)
	}

	t1 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Millisecond)
	if shared.NewULID(t1) >= shared.NewULID(t2) {
		t.Fatalf("expected later timestamp ULID to sort after earlier timestamp")
	}
}

func TestCanonicalJSONAndHashChainDeterminism(t *testing.T) {
	a := map[string]any{
		"z": 1,
		"a": map[string]any{"b": true, "a": "hello"},
	}
	b := map[string]any{
		"a": map[string]any{"a": "hello", "b": true},
		"z": 1,
	}

	hashA, canonA, err := shared.PayloadHash(a)
	if err != nil {
		t.Fatalf("PayloadHash(a) error: %v", err)
	}
	hashB, canonB, err := shared.PayloadHash(b)
	if err != nil {
		t.Fatalf("PayloadHash(b) error: %v", err)
	}

	if string(canonA) != `{"a":{"a":"hello","b":true},"z":1}` {
		t.Fatalf("unexpected canonical json: %s", canonA)
	}
	if string(canonA) != string(canonB) || hashA != hashB {
		t.Fatalf("expected identical canonical JSON and SHA-256: %s vs %s", hashA, hashB)
	}

	c1 := shared.ChainHash(shared.GenesisPrevHash, hashA)
	c2 := shared.ChainHash(shared.GenesisPrevHash, hashB)
	if len(c1) != 64 || c1 != c2 {
		t.Fatalf("unexpected chain hash: %q vs %q", c1, c2)
	}
}
