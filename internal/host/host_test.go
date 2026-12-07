package host

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNormalizePublicKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 524))
	got, err := NormalizePublicKey([]byte("  " + key + "\tuser@host\n"))
	if err != nil || string(got) != key+" user@host\n" {
		t.Fatalf("normalization: %q %v", got, err)
	}
	for _, input := range []string{"-----BEGIN PRIVATE KEY-----", key + "\n" + key, key + "\r" + key, key + " " + key, key + " one two", ""} {
		if _, err := NormalizePublicKey([]byte(input)); err == nil {
			t.Fatalf("accepted invalid input %q", input[:min(len(input), 50)])
		}
	}
	if _, err := NormalizePublicKey([]byte(strings.Repeat("a", 8193))); err == nil {
		t.Fatal("accepted oversized key")
	}
}
