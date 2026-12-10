package service

import (
	"bytes"
	"io"
)

// bedrockTestSSEReader adapts the existing AWS EventStream decoder to the shared
// Claude test parser without buffering the full response or spawning a goroutine.
type bedrockTestSSEReader struct {
	decoder *bedrockEventStreamDecoder
	pending bytes.Buffer
}

func (r *bedrockTestSSEReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.pending.Len() == 0 {
		payload, err := r.decoder.Decode()
		if err != nil {
			return 0, err
		}
		data := extractBedrockChunkData(payload)
		if len(data) == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		r.pending.WriteString("data: ")
		r.pending.Write(data)
		r.pending.WriteString("\n\n")
	}
	return r.pending.Read(p)
}
