package agents

import "strings"

// textFlushThreshold is how much streamed text is accumulated before it is
// persisted as one event. Small enough to keep the live view responsive, big
// enough that a long answer is tens of inserts instead of thousands.
const textFlushThreshold = 2048

// textDeltaBuffer coalesces streamed text deltas.
type textDeltaBuffer struct {
	threshold int
	text      strings.Builder
}

// add appends a delta and returns the accumulated text once it reaches the
// threshold.
func (b *textDeltaBuffer) add(delta string) (string, bool) {
	b.text.WriteString(delta)
	if b.text.Len() < b.threshold {
		return "", false
	}
	return b.take(), true
}

// take returns and clears everything buffered.
func (b *textDeltaBuffer) take() string {
	text := b.text.String()
	b.text.Reset()
	return text
}
