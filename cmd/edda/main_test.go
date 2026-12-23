package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunSelfCheckNoPHILeak(t *testing.T) {
	var buf bytes.Buffer
	if err := runSelfCheck(&buf); err != nil {
		t.Fatalf("runSelfCheck failed: %v", err)
	}
	output := buf.String()
	if !strings.Contains(output, "edda self-check OK") {
		t.Fatalf("unexpected self-check output: %q", output)
	}
	forbidden := []string{"Paciente", "Profesional", "XXXX010101", "Nota borrador", "AGE-SECRET-KEY"}
	for _, tok := range forbidden {
		if strings.Contains(output, tok) {
			t.Fatalf("sensitive token %q leaked into self-check output: %q", tok, output)
		}
	}
}
