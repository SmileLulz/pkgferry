package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGenerateBundleScript(t *testing.T) {
	outputPath := filepath.Join(
		t.TempDir(),
		"scripts",
		"example-app.sh",
	)

	var output bytes.Buffer

	if err := generateBundleScript(
		&output,
		outputPath,
		false,
	); err != nil {
		t.Fatalf("generateBundleScript(): %v", err)
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}

	script := string(data)

	expected := []string{
		"#!/usr/bin/env bash",
		"APP_ID=\"example-app\"",
		"APP_NAME=",
		"RELEASE_URL=",
		"APP_ENTRYPOINT=",
		"install",
		"bundle",
		"--id",
		"--name",
		"--release-url",
		"--entrypoint",
		"--asset-regex",
		"--checksum-url",
		"--signature-url",
		"--gpg-key-url",
		"--gpg-fingerprint",
		"--require-signature",
		"--desktop-integration",
		"--no-desktop-integration",
		"--terminal",
		"--icon-url",
		"exec \"${args[@]}\" \"$@\"",
	}

	for _, value := range expected {
		if !strings.Contains(script, value) {
			t.Errorf("generated script is missing %q", value)
		}
	}

	if !strings.Contains(
		output.String(),
		"Generated bundle installer:",
	) {
		t.Error("missing generation success message")
	}

	info, err := os.Stat(outputPath)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" &&
		info.Mode().Perm()&0o111 == 0 {
		t.Error("generated script is not executable")
	}
}

func TestGenerateBundleScriptRejectsEmptyPath(t *testing.T) {
	var output bytes.Buffer

	err := generateBundleScript(&output, "", false)
	if err == nil {
		t.Fatal("expected empty output path to be rejected")
	}
}

func TestGenerateBundleScriptProtectsExistingFile(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "example.sh")

	if err := os.WriteFile(
		outputPath,
		[]byte("original content"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer

	err := generateBundleScript(&output, outputPath, false)
	if err == nil {
		t.Fatal("expected existing file to be protected")
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "original content" {
		t.Error("existing file was modified")
	}
}

func TestGenerateBundleScriptForceOverwrite(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "example.sh")

	if err := os.WriteFile(
		outputPath,
		[]byte("old content"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer

	if err := generateBundleScript(&output, outputPath, true); err != nil {
		t.Fatalf("generateBundleScript(force): %v", err)
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(data), "old content") {
		t.Error("old contents were not replaced")
	}

	if !strings.Contains(string(data), "install") ||
		!strings.Contains(string(data), "bundle") {
		t.Error("generated bundle installer is incomplete")
	}
}

func TestGenerateCommandRegistersBundle(t *testing.T) {
	root := NewRootCommand()

	var generateCommandFound bool
	var bundleCommandFound bool

	for _, command := range root.Commands() {
		if command.Name() != "generate" {
			continue
		}

		generateCommandFound = true

		for _, child := range command.Commands() {
			if child.Name() == "bundle" {
				bundleCommandFound = true
				break
			}
		}
	}

	if !generateCommandFound {
		t.Fatal("generate command is not registered")
	}

	if !bundleCommandFound {
		t.Fatal("generate bundle command is not registered")
	}
}
