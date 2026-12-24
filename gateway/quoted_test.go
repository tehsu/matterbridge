package gateway

import (
	"encoding/json"
	"testing"

	"github.com/42wim/matterbridge/bridge"
	"github.com/42wim/matterbridge/bridge/config"
	"github.com/stretchr/testify/assert"
)

type recordingBridge struct{ sent []config.Message }

func (r *recordingBridge) Send(msg config.Message) (string, error) {
	r.sent = append(r.sent, msg)
	return "", nil
}
func (r *recordingBridge) Connect() error                         { return nil }
func (r *recordingBridge) JoinChannel(_ config.ChannelInfo) error { return nil }
func (r *recordingBridge) Disconnect() error                      { return nil }

// A reply to a message the gateway has no record of loses its ParentID, but a
// client of the API bridge still gets to see what the reply was about.
func TestQuotedTextReachesTheAPIWithoutACachedParent(t *testing.T) {
	recorder := &recordingBridge{}
	factory := map[string]bridge.Factory{
		"whatsapp": func(*bridge.Config) bridge.Bridger { return &recordingBridge{} },
		"api":      func(*bridge.Config) bridge.Bridger { return recorder },
	}

	router := maketestRouterWith([]byte(`
[whatsapp.test]
Number="+15550000001"
[api.test]
PreserveThreading=true

[[gateway]]
name="gw"
enable=true

[[gateway.inout]]
account="whatsapp.test"
channel="120363000000000001@g.us"

[[gateway.inout]]
account="api.test"
channel="api"
`), factory)
	gw := router.Gateways["gw"]

	gw.handleMessage(&config.Message{
		Text:           "@bot can you do a write up?",
		Channel:        "120363000000000001@g.us",
		Account:        "whatsapp.test",
		Protocol:       "whatsapp",
		Gateway:        "gw",
		ParentID:       "15550000001@s.whatsapp.net/3EB0OLD",
		ParentText:     "Test notice",
		ParentUsername: "Example Org",
	}, gw.Bridges["api.test"])

	if assert.Len(t, recorder.sent, 1) {
		data, err := json.Marshal(recorder.sent[0])
		assert.NoError(t, err)

		var got map[string]interface{}
		assert.NoError(t, json.Unmarshal(data, &got))
		assert.Equal(t, config.ParentIDNotFound, got["parent_id"])
		assert.Equal(t, "Test notice", got["parent_text"])
		assert.Equal(t, "Example Org", got["parent_username"])
	}
}

func TestMessageWithoutAQuoteHasNoParentFields(t *testing.T) {
	data, err := json.Marshal(config.Message{Text: "hello"})
	assert.NoError(t, err)
	assert.NotContains(t, string(data), "parent_text")
	assert.NotContains(t, string(data), "parent_username")
}
