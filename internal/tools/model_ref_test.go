package tools

import "testing"

func TestRunOptionsModelRefCarriesTheSessionProvider(t *testing.T) {
	if got := (RunOptions{Provider: "work", Model: "gpt-5"}).ModelRef(); got != "work/gpt-5" {
		t.Errorf("ModelRef = %q, want work/gpt-5", got)
	}
	// A session whose provider is unknown must not invent one for the child.
	if got := (RunOptions{Model: "gpt-5"}).ModelRef(); got != "gpt-5" {
		t.Errorf("ModelRef without provider = %q, want the bare model", got)
	}
}
