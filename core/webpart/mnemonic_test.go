package webpart

import (
	"strings"
	"testing"
	"time"
)

func TestParseMnemonicKeepsAtMostThreeExamples(t *testing.T) {
	answer := `{"tip":"t","examples":[` + strings.Repeat(`{"text":"a","reading":"a","meaning":"a"},`, 4) + `{"text":"a","reading":"a","meaning":"a"}]}`
	m, err := parseMnemonic(answer, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Examples) != maxMnemonicExamples {
		t.Errorf("kept %d examples, want %d", len(m.Examples), maxMnemonicExamples)
	}
}
