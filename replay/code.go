package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
)

// onchainCode fetches the realm's deployed files with vm/qfile, saves them
// under dir, and reports how they compare with examples/.
func onchainCode(remote, gnoroot, realm, dir string) error {
	c, err := client.NewHTTPClient(remote)
	if err != nil {
		return err
	}
	q := func(path string) (string, error) {
		r, err := c.ABCIQuery(context.Background(), "vm/qfile", []byte(path))
		if err != nil {
			return "", err
		}
		if r.Response.Error != nil {
			return "", fmt.Errorf("vm/qfile %s: %v", path, r.Response.Error)
		}
		return string(r.Response.Data), nil
	}
	list, err := q(realm)
	if err != nil {
		return err
	}
	os.MkdirAll(dir, 0o755)
	ex := filepath.Join(gnoroot, "examples", realm)
	var diff []string
	n := 0
	onchain := map[string]bool{}
	for _, name := range strings.Fields(list) {
		onchain[name] = true
		body, err := q(realm + "/" + name)
		if err != nil {
			return err
		}
		n++
		os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
		local, err := os.ReadFile(filepath.Join(ex, name))
		if err != nil {
			diff = append(diff, name+" (not in examples)")
		} else if string(local) != body {
			diff = append(diff, name)
		}
	}
	locals, _ := filepath.Glob(filepath.Join(ex, "*"))
	for _, l := range locals {
		if !onchain[filepath.Base(l)] {
			diff = append(diff, filepath.Base(l)+" (only in examples)")
		}
	}
	verdict := "same as examples/"
	if len(diff) > 0 {
		verdict = "differs from examples/: " + strings.Join(diff, ", ")
	}
	fmt.Printf("on-chain code: %s, %d files via vm/qfile (saved in %s); %s\n", realm, n, dir, verdict)
	return nil
}
