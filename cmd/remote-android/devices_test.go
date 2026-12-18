package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDevicesJSONReportsContractErrors(t *testing.T) {
	home, err := os.MkdirTemp("", "dp")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	for _, args := range [][]string{{"devices", "--json"}, {"device", "start", "dev35", "--json"}, {"device", "connect", "dev35", "--json"}} {
		var out bytes.Buffer
		err := run(context.Background(), args, os.Stdin, &out, &out)
		var reported reportedError
		var body struct{ Code, Error string }
		if !errors.As(err, &reported) || json.Unmarshal(out.Bytes(), &body) != nil || body.Code != "not_linked" || body.Error == "" {
			t.Fatalf("%v: err=%v output=%s", args, err, out.String())
		}
	}
	var out bytes.Buffer
	err = run(context.Background(), []string{"device", "stop", "dev35", "--as", "device", "--json"}, os.Stdin, &out, &out)
	if !errors.As(err, new(reportedError)) || !bytes.Contains(out.Bytes(), []byte(`"code":"invalid"`)) {
		t.Fatalf("--as on stop: %v %s", err, out.String())
	}
	if err := run(context.Background(), []string{"devices", "--watch"}, os.Stdin, &out, &out); err == nil {
		t.Fatal("--watch requires --json")
	}
}
