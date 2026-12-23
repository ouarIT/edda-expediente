package clinical

import (
	"testing"
	"time"
)

func TestNewULIDFormatAndOrdering(t *testing.T) {
	t1 := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Millisecond)

	u1, err := NewULID(t1)
	if err != nil {
		t.Fatalf("NewULID(t1) failed: %v", err)
	}
	u2, err := NewULID(t2)
	if err != nil {
		t.Fatalf("NewULID(t2) failed: %v", err)
	}
	if !IsValidULID(u1) || !IsValidULID(u2) {
		t.Fatalf("generated invalid ULIDs: %q, %q", u1, u2)
	}
	if !(u1 < u2) {
		t.Fatalf("expected lexicographical ordering u1 < u2: %q vs %q", u1, u2)
	}

	// Out-of-range negative timestamp must be rejected.
	if _, err := NewULID(time.UnixMilli(-1)); err == nil {
		t.Fatal("expected error for negative timestamp")
	}
}

func TestIsValidULIDRejections(t *testing.T) {
	invalid := []string{
		"",
		"short",
		"80000000000000000000000000", // first char > '7' (overflow)
		"01ARZ3NDEKTSV4RRFFQ69G5FAI", // 'I' not in Crockford alphabet
		"01ARZ3NDEKTSV4RRFFQ69G5FAL", // 'L' not in Crockford alphabet
		"01ARZ3NDEKTSV4RRFFQ69G5FAO", // 'O' not in Crockford alphabet
		"01ARZ3NDEKTSV4RRFFQ69G5FAU", // 'U' not in Crockford alphabet
		"01arz3ndektsv4rrffq69g5fav", // lowercase
	}
	for _, s := range invalid {
		if IsValidULID(s) {
			t.Fatalf("expected IsValidULID(%q) to be false", s)
		}
	}
}

func FuzzULIDTimestampAndValidator(f *testing.F) {
	f.Add(int64(0), "01ARZ3NDEKTSV4RRFFQ69G5FAV")
	f.Add(int64(1798048800000), "8ZZZZZZZZZZZZZZZZZZZZZZZZZ")
	f.Add(int64(-100), "invalid")

	f.Fuzz(func(t *testing.T, ms int64, candidate string) {
		_ = IsValidULID(candidate)

		if ms >= 0 && uint64(ms) <= (1<<48-1) {
			u, err := NewULID(time.UnixMilli(ms).UTC())
			if err != nil {
				t.Fatalf("NewULID failed for valid ms %d: %v", ms, err)
			}
			if !IsValidULID(u) {
				t.Fatalf("NewULID produced invalid ULID %q for ms %d", u, ms)
			}
		} else {
			if _, err := NewULID(time.UnixMilli(ms).UTC()); err == nil {
				t.Fatalf("expected NewULID to fail for out-of-range ms %d", ms)
			}
		}
	})
}
