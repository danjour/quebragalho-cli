package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

func TestAnImageOnlyResultSaysWhatItReturned(t *testing.T) {
	tool := registryTool{
		conn: newMCPServerConn(Server{}, &nonTextClient{content: []Content{
			{Type: "image", MimeType: "image/png"},
		}}),
		server: Server{Name: "shots"},
		remote: RemoteTool{Name: "screenshot"},
	}

	result := tool.Run(context.Background(), map[string]any{})

	if strings.Contains(result.Output, "(empty MCP tool result)") {
		t.Fatalf("an image-only result still reports empty, so the model will retry:\n%s", result.Output)
	}
	if !strings.Contains(result.Output, "image/png") {
		t.Errorf("the output does not name what the server returned:\n%s", result.Output)
	}
	if !strings.Contains(result.Output, "Retrying cannot recover this payload.") {
		t.Errorf("the output does not tell the model retrying is pointless:\n%s", result.Output)
	}
	if strings.Contains(result.Output, "will return the same thing") {
		t.Errorf("the output promises an identical response, which a fresh call cannot guarantee:\n%s", result.Output)
	}
	if result.Status != tools.StatusOK {
		t.Errorf("status = %v, want OK: the call succeeded, we just cannot forward the payload", result.Status)
	}
}

func TestTextAlongsideAnImageStillReportsTheImage(t *testing.T) {
	tool := registryTool{
		conn: newMCPServerConn(Server{}, &nonTextClient{content: []Content{
			{Type: "text", Text: "captured the page"},
			{Type: "image", MimeType: "image/png"},
		}}),
		server: Server{Name: "shots"},
		remote: RemoteTool{Name: "screenshot"},
	}

	result := tool.Run(context.Background(), map[string]any{})

	if !strings.Contains(result.Output, "captured the page") {
		t.Errorf("the text block was lost:\n%s", result.Output)
	}
	if !strings.Contains(result.Output, "image/png") {
		t.Errorf("the dropped image was not mentioned:\n%s", result.Output)
	}
}

func TestATextOnlyResultIsUnchanged(t *testing.T) {
	tool := registryTool{
		conn:   newMCPServerConn(Server{}, &nonTextClient{content: []Content{{Type: "text", Text: "plain answer"}}}),
		server: Server{Name: "shots"},
		remote: RemoteTool{Name: "lookup"},
	}

	if got := tool.Run(context.Background(), map[string]any{}).Output; got != "plain answer" {
		t.Fatalf("output = %q, want exactly %q", got, "plain answer")
	}
}

func TestDroppedContentSummaryNamesTheBlocks(t *testing.T) {
	tests := []struct {
		name    string
		content []Content
		want    string
	}{
		{
			name:    "nothing dropped",
			content: []Content{{Type: "text", Text: "hi"}},
			want:    "",
		},
		{
			name:    "no content at all",
			content: nil,
			want:    "",
		},
		{
			name:    "one image with a mime type",
			content: []Content{{Type: "image", MimeType: "image/png"}},
			want:    "1 image/png block",
		},
		{
			name:    "one image without a mime type",
			content: []Content{{Type: "image"}},
			want:    "1 image block",
		},
		{
			name: "several of the same kind are counted, not repeated",
			content: []Content{
				{Type: "image", MimeType: "image/png"},
				{Type: "image", MimeType: "image/png"},
			},
			want: "2 image/png blocks",
		},
		{
			name: "mixed kinds",
			content: []Content{
				{Type: "text", Text: "ignored here"},
				{Type: "resource"},
				{Type: "audio", MimeType: "audio/wav"},
				{Type: "resource"},
			},
			want: "2 resource blocks, 1 audio/wav block",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := DroppedContentSummary(test.content); got != test.want {
				t.Fatalf("DroppedContentSummary() = %q, want %q", got, test.want)
			}
		})
	}
}

type nonTextClient struct {
	content []Content
}

func (client *nonTextClient) ListTools(context.Context) ([]RemoteTool, error) { return nil, nil }

func (client *nonTextClient) CallTool(context.Context, string, map[string]any) (CallToolResult, error) {
	return CallToolResult{Content: client.content}, nil
}

func (client *nonTextClient) Close() error { return nil }
