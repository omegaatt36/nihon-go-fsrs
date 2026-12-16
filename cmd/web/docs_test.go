package main

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestFlagsDocumented(t *testing.T) {
	testutil.AssertFlagsDocumented(t, "../../docs/configuration.md", flags())
}
