//go:build whatsappmulti
// +build whatsappmulti

package bwhatsapp

import (
	"testing"

	"github.com/42wim/matterbridge/bridge"
	"github.com/42wim/matterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	goproto "google.golang.org/protobuf/proto"
)

const (
	groupID   = "120363000000000001"
	botPhone  = "15550000001"
	botLID    = "200000000000001"
	aliPhone  = "15550000002"
	noticeTxt = "🕊️ *Test notice* — Jane Example\n• Name: Jane Example\n• Point of contact: John Example"
)

func newTestBridge() (*Bwhatsapp, chan config.Message) {
	remote := make(chan config.Message, 1)
	botJID := types.NewADJID(botPhone, 0, 7)

	return &Bwhatsapp{
		Config: &bridge.Config{
			Bridge: &bridge.Bridge{
				Account:  "whatsapp.test",
				Protocol: "whatsapp",
				Log:      logrus.NewEntry(logrus.New()),
			},
			Remote: remote,
		},
		wc: &whatsmeow.Client{Store: &store.Device{
			ID:       &botJID,
			LID:      types.NewJID(botLID, types.HiddenUserServer),
			PushName: "Example Org",
		}},
		contacts: map[types.JID]types.ContactInfo{
			types.NewJID(aliPhone, types.DefaultUserServer): {FullName: "Ali Example"},
		},
		userAvatars: map[string]string{},
	}, remote
}

func reply(text, quotedParticipant string, quoted *proto.Message) *proto.Message {
	return &proto.Message{ExtendedTextMessage: &proto.ExtendedTextMessage{
		Text: goproto.String(text),
		ContextInfo: &proto.ContextInfo{
			StanzaID:      goproto.String("3EB0QUOTED"),
			Participant:   goproto.String(quotedParticipant),
			QuotedMessage: quoted,
		},
	}}
}

func receive(t *testing.T, msg *proto.Message) config.Message {
	t.Helper()

	b, remote := newTestBridge()
	info := types.MessageInfo{ID: "3EB0REPLY"}
	info.Sender = types.NewJID(aliPhone, types.DefaultUserServer)
	info.Chat = types.NewJID(groupID, types.GroupServer)
	b.handleTextMessage(info, msg)

	return <-remote
}

// A post made through the bridge's own account, quoted by somebody else: the
// gateway may have no record of it, but its text is in the reply.
func TestReplyCarriesQuotedText(t *testing.T) {
	for name, participant := range map[string]string{
		"phone number JID": botPhone + "@s.whatsapp.net",
		"with device":      botPhone + ":7@s.whatsapp.net",
		"LID":              botLID + "@lid",
	} {
		t.Run(name, func(t *testing.T) {
			rmsg := receive(t, reply("@bot can you do a write up?", participant,
				&proto.Message{Conversation: goproto.String(noticeTxt)}))

			assert.Equal(t, "@bot can you do a write up?", rmsg.Text)
			assert.Equal(t, noticeTxt, rmsg.ParentText)
			assert.Equal(t, "Example Org", rmsg.ParentUsername)
			assert.NotEmpty(t, rmsg.ParentID)
		})
	}
}

func TestReplyToSomebodyElse(t *testing.T) {
	rmsg := receive(t, reply("agreed", aliPhone+"@s.whatsapp.net",
		&proto.Message{Conversation: goproto.String("dinner at 7")}))

	assert.Equal(t, "dinner at 7", rmsg.ParentText)
	assert.Equal(t, "Ali Example", rmsg.ParentUsername)
}

func TestMessageThatIsNotAReply(t *testing.T) {
	for name, msg := range map[string]*proto.Message{
		"plain": {Conversation: goproto.String("hello")},
		"link preview": {ExtendedTextMessage: &proto.ExtendedTextMessage{
			Text: goproto.String("hello"),
		}},
		"disappearing chat": {ExtendedTextMessage: &proto.ExtendedTextMessage{
			Text:        goproto.String("hello"),
			ContextInfo: &proto.ContextInfo{Expiration: goproto.Uint32(86400)},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			rmsg := receive(t, msg)

			assert.Equal(t, "hello", rmsg.Text)
			assert.Empty(t, rmsg.ParentID)
			assert.Empty(t, rmsg.ParentText)
			assert.Empty(t, rmsg.ParentUsername)
		})
	}
}

func TestQuotedText(t *testing.T) {
	image := &proto.Message{ImageMessage: &proto.ImageMessage{Caption: goproto.String("the flyer")}}

	for name, tc := range map[string]struct {
		msg  *proto.Message
		want string
	}{
		"nil":          {nil, ""},
		"empty":        {&proto.Message{}, ""},
		"conversation": {&proto.Message{Conversation: goproto.String("hi")}, "hi"},
		"extended text": {&proto.Message{ExtendedTextMessage: &proto.ExtendedTextMessage{
			Text: goproto.String("see https://example.com"),
		}}, "see https://example.com"},
		"mention is named, not numbered": {&proto.Message{ExtendedTextMessage: &proto.ExtendedTextMessage{
			Text:        goproto.String("ask @" + aliPhone),
			ContextInfo: &proto.ContextInfo{MentionedJID: []string{aliPhone + "@s.whatsapp.net"}},
		}}, "ask @Ali Example"},
		"image caption":    {image, "the flyer"},
		"image no caption": {&proto.Message{ImageMessage: &proto.ImageMessage{}}, "[image]"},
		"video no caption": {&proto.Message{VideoMessage: &proto.VideoMessage{}}, "[video]"},
		"audio":            {&proto.Message{AudioMessage: &proto.AudioMessage{}}, "[audio message]"},
		"document": {&proto.Message{DocumentMessage: &proto.DocumentMessage{
			FileName: goproto.String("agenda.pdf"),
		}}, "[document] agenda.pdf"},
		"disappearing": {&proto.Message{EphemeralMessage: &proto.FutureProofMessage{Message: image}}, "the flyer"},
		"captioned document": {&proto.Message{DocumentWithCaptionMessage: &proto.FutureProofMessage{
			Message: &proto.Message{DocumentMessage: &proto.DocumentMessage{Caption: goproto.String("the agenda")}},
		}}, "the agenda"},
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := newTestBridge()
			assert.Equal(t, tc.want, b.quotedText(tc.msg))
		})
	}
}
