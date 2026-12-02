// Command importcontract copies a pinned contract bundle from a clean local
// pointcosm-sdk-contracts checkout into contracts/.
//
// Usage: go run ./internal/importcontract <repository> -revision <40-hex> [-check]
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var copied = map[string]string{
	"contracts/customer/openapi.json":   "customer-openapi.json",
	"contracts/customer/manifest.json":  "customer-manifest.json",
	"contracts/auth/openapi.json":       "auth-openapi.json",
	"contracts/auth/manifest.json":      "auth-manifest.json",
	"sensitive-fields.json":             "sensitive-fields.json",
	"bundle.json":                       "bundle.json",
	"fixtures/envelopes/success.json":   "fixtures/envelopes/success.json",
	"fixtures/envelopes/error-401.json": "fixtures/envelopes/error-401.json",
	"fixtures/envelopes/error-403.json": "fixtures/envelopes/error-403.json",
	"fixtures/envelopes/error-422.json": "fixtures/envelopes/error-422.json",
	"fixtures/envelopes/error-500.json": "fixtures/envelopes/error-500.json",
	"fixtures/auth/token-success.json":  "fixtures/auth/token-success.json",
	"fixtures/auth/token-error.json":    "fixtures/auth/token-error.json",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "importcontract:", err)
		os.Exit(1)
	}
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func run() error {
	if len(os.Args) < 2 || strings.HasPrefix(os.Args[1], "-") {
		return fmt.Errorf("usage: importcontract <repository> -revision <full commit> [-check]")
	}
	repository := os.Args[1]
	flags := flag.NewFlagSet("importcontract", flag.ContinueOnError)
	revision := flags.String("revision", "", "full contracts commit")
	check := flags.Bool("check", false, "verify instead of writing")
	if err := flags.Parse(os.Args[2:]); err != nil {
		return err
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(*revision) {
		return fmt.Errorf("-revision must be a full lowercase commit")
	}
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", repository}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != *revision {
		return fmt.Errorf("contracts checkout HEAD does not match the requested revision")
	}
	status, err := git("status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("contracts checkout has tracked or untracked changes")
	}
	source, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}

	bundleBytes, err := os.ReadFile(filepath.Join(source, "bundle.json"))
	if err != nil {
		return err
	}
	var bundle struct {
		ReleaseVersion string `json:"release_version"`
		Artifacts      map[string]struct {
			SHA256 string `json:"sha256"`
			Size   int    `json:"size"`
		} `json:"artifacts"`
		Contracts map[string]struct {
			SHA256 string `json:"sha256"`
		} `json:"contracts"`
	}
	if err := json.Unmarshal(bundleBytes, &bundle); err != nil {
		return err
	}
	for path, evidence := range bundle.Artifacts {
		data, err := os.ReadFile(filepath.Join(source, path))
		if err != nil {
			return err
		}
		if digest(data) != evidence.SHA256 || len(data) != evidence.Size {
			return fmt.Errorf("bundle artifact differs from its declared hash: %s", path)
		}
	}

	outputs := map[string][]byte{}
	for from, to := range copied {
		data, err := os.ReadFile(filepath.Join(source, from))
		if err != nil {
			return err
		}
		outputs[to] = data
	}
	type hash struct {
		SHA256 string `json:"sha256"`
	}
	provenance, err := json.MarshalIndent(map[string]any{
		"source": map[string]any{
			"repository":   "pointcosm-studio/pointcosm-sdk-contracts",
			"revision":     *revision,
			"working_tree": map[string]bool{"dirty": false},
		},
		"bundle": map[string]string{"release": bundle.ReleaseVersion, "sha256": digest(bundleBytes)},
		"contracts": map[string]hash{
			"customer": {bundle.Contracts["customer"].SHA256},
			"auth":     {bundle.Contracts["auth"].SHA256},
		},
	}, "", "  ")
	if err != nil {
		return err
	}
	outputs["provenance.json"] = append(provenance, '\n')

	for name, data := range outputs {
		target := filepath.Join("contracts", name)
		if *check {
			current, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(current, data) {
				return fmt.Errorf("imported file differs: %s", name)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}
	verb := "imported"
	if *check {
		verb = "verified"
	}
	fmt.Printf("%s contract bundle %s @ %s\n", verb, bundle.ReleaseVersion, *revision)
	return nil
}
