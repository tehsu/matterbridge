package bmatrix

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitReplyFallback(t *testing.T) {
	for name, tc := range map[string]struct{ body, quote, reply string }{
		"no quote":        {"can you do a write up?", "", "can you do a write up?"},
		"quote and reply": {"> <@a:example.org> line one\n> line two\n\nwrite it up", "<@a:example.org> line one\nline two", "\nwrite it up"},
		"only a quote":    {"> <@a:example.org> line one", "<@a:example.org> line one", ""},
	} {
		quote, reply := splitReplyFallback(tc.body)
		assert.Equal(t, tc.quote, quote, name)
		assert.Equal(t, tc.reply, reply, name)
	}
}
