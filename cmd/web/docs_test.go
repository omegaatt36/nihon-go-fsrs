package main

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestFlagsDocumented(t *testing.T) {
	for _, page := range []string{"../../docs/configuration.md", "../../docs/zh-TW/configuration.md"} {
		testutil.AssertFlagsDocumented(t, page, flags())
	}
}
