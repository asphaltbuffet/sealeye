package main

import (
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestDefinitions(t *testing.T) {
	t.Parallel()
	sealeyetest.Check(t, newHarbor)
}
