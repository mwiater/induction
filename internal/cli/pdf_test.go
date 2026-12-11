package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestPDFPreview(t *testing.T) {
	command := NewRootCommand()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"tools", "preview-pdf", "--file", "../../data/fixtures/documents/fixture-01.pdf"})

	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(output.String()) == "" {
		t.Fatal("expected extracted PDF text")
	}
}

func TestPDFPreviewRequiresFile(t *testing.T) {
	command := NewRootCommand()
	command.SetArgs([]string{"tools", "preview-pdf"})

	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "required flag(s) \"file\"") {
		t.Fatalf("error=%v, want required file flag error", err)
	}
}
