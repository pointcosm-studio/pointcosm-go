package pointcosm

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

const redacted = "[REDACTED]"

// Secret is a sensitive string that stays out of fmt output, logs and JSON.
type Secret struct {
	value string
}

// Reveal returns the raw value. Never log or persist the result.
func (s Secret) Reveal() string { return s.value }

// String returns a fixed placeholder.
func (Secret) String() string { return redacted }

// Format writes the placeholder for every fmt verb, including %#v.
func (Secret) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// LogValue keeps the value out of log/slog records.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON writes the placeholder, so re-encoding a response never leaks the value.
func (Secret) MarshalJSON() ([]byte, error) { return json.Marshal(redacted) }

// UnmarshalJSON reads a JSON string.
func (s *Secret) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &s.value) }
