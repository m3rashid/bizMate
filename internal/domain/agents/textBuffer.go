package agents

import "strings"

// textFlushThreshold batches streamed text into one event, balancing live-view responsiveness against insert count.
const textFlushThreshold = 2048

type textDeltaBuffer struct {
	threshold int
	text      strings.Builder
}

// add appends a delta and returns the accumulated text once it reaches the threshold.
func (b *textDeltaBuffer) add(delta string) (string, bool) {
	b.text.WriteString(delta)
	if b.text.Len() < b.threshold {
		return "", false
	}
	return b.take(), true
}

func (b *textDeltaBuffer) take() string {
	text := b.text.String()
	b.text.Reset()
	return text
}
