package main

import (
	"bytes"
	"os"
	"testing"
)

func TestSiteTrialMatchesTheDrill(t *testing.T) {
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../site/trial.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("site/trial.json is out of date: run `task site-trial`")
	}
}
