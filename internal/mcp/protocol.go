package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

var mcpKnownProtocolVersions = []string{"2024-11-05", "2025-03-26", "2025-06-18"}

func latestMCPProtocolVersion() string {
	return mcpKnownProtocolVersions[len(mcpKnownProtocolVersions)-1]
}

func knownMCPProtocolVersion(version string) bool {
	for _, known := range mcpKnownProtocolVersions {
		if version == known {
			return true
		}
	}
	return false
}

func negotiateMCPProtocolVersion(serverVersion string) (string, error) {
	serverVersion = strings.TrimSpace(serverVersion)
	if serverVersion == "" {
		return "", fmt.Errorf("servidor MCP não informou protocolVersion na resposta do initialize (implementadas: %s)",
			strings.Join(mcpKnownProtocolVersions, ", "))
	}
	if knownMCPProtocolVersion(serverVersion) {
		return serverVersion, nil
	}
	return "", fmt.Errorf("servidor MCP exige protocolVersion %q, que não é suportada (implementadas: %s)",
		serverVersion, strings.Join(mcpKnownProtocolVersions, ", "))
}

const maxMessageBytes = 64 * 1024 * 1024

type rpcMessage struct {
	JSONRPC       string          `json:"jsonrpc,omitempty"`
	ID            any             `json:"id,omitempty"`
	Method        string          `json:"method,omitempty"`
	Params        json.RawMessage `json:"params,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
	Error         *rpcError       `json:"error,omitempty"`
	methodPresent bool            `json:"-"`
}

func (m rpcMessage) isRequestOrNotification() bool {
	return m.methodPresent || m.Method != ""
}

func (m *rpcMessage) UnmarshalJSON(data []byte) error {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var wire struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Params  json.RawMessage `json:"params"`
		Result  json.RawMessage `json:"result"`
		Error   *rpcError       `json:"error"`
	}
	if err := decoder.Decode(&wire); err != nil {
		return err
	}
	m.JSONRPC = wire.JSONRPC
	m.ID = wire.ID
	m.Params = wire.Params
	m.Result = wire.Result
	m.Error = wire.Error
	if raw, ok := probe["method"]; ok {
		m.methodPresent = true
		var method string
		if err := json.Unmarshal(raw, &method); err == nil {
			m.Method = method
		}
	}
	return nil
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type messageReader struct {
	reader *bufio.Reader
}

type messageWriter struct {
	mu     sync.Mutex
	writer *bufio.Writer
}

func newMessageReader(reader io.Reader) *messageReader {
	return &messageReader{reader: bufio.NewReader(reader)}
}

func newMessageWriter(writer io.Writer) *messageWriter {
	return &messageWriter{writer: bufio.NewWriter(writer)}
}

func (reader *messageReader) read() (rpcMessage, error) {
	for {
		line, err := reader.readLine()
		if err != nil {
			if errors.Is(err, io.EOF) {
				if trimmed := strings.TrimSpace(line); isJSONStart(trimmed) {
					return decodeMessage([]byte(trimmed))
				}
			}
			return rpcMessage{}, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if isJSONStart(trimmed) {
			return decodeMessage([]byte(trimmed))
		}
		return reader.readHeaderFramed(strings.TrimRight(line, "\r\n"))
	}
}

func isJSONStart(s string) bool {
	return s != "" && (s[0] == '{' || s[0] == '[')
}

func decodeMessage(body []byte) (rpcMessage, error) {
	var message rpcMessage
	if err := json.Unmarshal(body, &message); err != nil {
		return rpcMessage{}, fmt.Errorf("invalid MCP JSON-RPC message: %w", err)
	}
	return message, nil
}

func (reader *messageReader) readLine() (string, error) {
	var buf []byte
	for {
		chunk, err := reader.reader.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > maxMessageBytes {
			return "", fmt.Errorf("MCP message exceeds %d-byte limit", maxMessageBytes)
		}
		if err == nil {
			return string(buf), nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return string(buf), err
	}
}

func (reader *messageReader) readHeaderFramed(firstLine string) (rpcMessage, error) {
	contentLength := 0
	line := firstLine
	for {
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "content-length") {
			parsed, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || parsed <= 0 {
				return rpcMessage{}, fmt.Errorf("invalid MCP content length %q", value)
			}
			if parsed > maxMessageBytes {
				return rpcMessage{}, fmt.Errorf("MCP content length %d exceeds %d-byte limit", parsed, maxMessageBytes)
			}
			contentLength = parsed
		}
		next, err := reader.readLine()
		if err != nil {
			return rpcMessage{}, err
		}
		if strings.TrimRight(next, "\r\n") == "" {
			break
		}
		line = strings.TrimRight(next, "\r\n")
	}
	if contentLength <= 0 {
		return rpcMessage{}, fmt.Errorf("missing MCP content length")
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(reader.reader, body); err != nil {
		return rpcMessage{}, err
	}
	return decodeMessage(body)
}

var errMessageSkipped = errors.New("MCP message skipped")

func (writer *messageWriter) write(message rpcMessage) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.writeLocked(message)
}

func (writer *messageWriter) writeUnless(message rpcMessage, skip func() bool) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if skip != nil && skip() {
		return errMessageSkipped
	}
	return writer.writeLocked(message)
}

func (writer *messageWriter) writeLocked(message rpcMessage) error {
	if message.JSONRPC == "" {
		message.JSONRPC = "2.0"
	}
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if _, err := writer.writer.Write(body); err != nil {
		return err
	}
	if err := writer.writer.WriteByte('\n'); err != nil {
		return err
	}
	return writer.writer.Flush()
}
