package main

import (
	"strings"
	"testing"
)

func TestReadCodeHandlesBackspaceAndWindowsEnter(t *testing.T) {
	got, err := readCode(strings.NewReader("0129\x7f345\r"))
	if err != nil || string(got) != "012345" {
		t.Fatal("backspace or CR was not recognized")
	}
}

func TestReadCodeCancelsWithoutReturningInput(t *testing.T) {
	got, err := readCode(strings.NewReader("012\x03"))
	if err == nil || got != nil {
		t.Fatal("Ctrl+C must cancel and discard the code")
	}
}

func TestReadCodeDoesNotTruncateAnOverlongCode(t *testing.T) {
	got, err := readCode(strings.NewReader("01234567\x7f\r"))
	if err == nil || got != nil {
		t.Fatal("an overlong code must not be submitted as six digits")
	}
}
