//go:build whatsappmulti
// +build whatsappmulti

package bwhatsapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/42wim/matterbridge/bridge/config"

	goproto "google.golang.org/protobuf/proto"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type ProfilePicInfo struct {
	URL    string `json:"eurl"`
	Tag    string `json:"tag"`
	Status int16  `json:"status"`
}

func (b *Bwhatsapp) reloadContacts() {
	// Fix: Add context.Background() as first parameter
	if _, err := b.wc.Store.Contacts.GetAllContacts(context.Background()); err != nil {
		b.Log.Errorf("error on update of contacts: %v", err)
	}

	// Fix: Add context.Background() as first parameter
	allcontacts, err := b.wc.Store.Contacts.GetAllContacts(context.Background())
	if err != nil {
		b.Log.Errorf("error on update of contacts: %v", err)
	}

	if len(allcontacts) > 0 {
		b.contacts = allcontacts
	}
}

func (b *Bwhatsapp) getSenderName(info types.MessageInfo) string {
	// Parse AD JID
	var senderJid types.JID
	senderJid.User, senderJid.Server = info.Sender.User, info.Sender.Server

	sender, exists := b.contacts[senderJid]

	if !exists || (sender.FullName == "" && sender.FirstName == "") {
		b.reloadContacts() // Contacts may need to be reloaded
		sender, exists = b.contacts[senderJid]
	}

	if exists && sender.FullName != "" {
		return sender.FullName
	}

	if info.PushName != "" {
		return info.PushName
	}

	if exists && sender.FirstName != "" {
		return sender.FirstName
	}

	return "Someone"
}

func (b *Bwhatsapp) getSenderNameFromJID(senderJid types.JID) string {
	sender, exists := b.contacts[senderJid]

	if !exists || (sender.FullName == "" && sender.FirstName == "") {
		b.reloadContacts() // Contacts may need to be reloaded
		sender, exists = b.contacts[senderJid]
	}

	if exists && sender.FullName != "" {
		return sender.FullName
	}

	if exists && sender.FirstName != "" {
		return sender.FirstName
	}

	if sender.PushName != "" {
		return sender.PushName
	}

	return "Someone"
}

func (b *Bwhatsapp) getSenderNotify(senderJid types.JID) string {
	sender, exists := b.contacts[senderJid]

	if !exists || (sender.FullName == "" && sender.PushName == "" && sender.FirstName == "") {
		b.reloadContacts() // Contacts may need to be reloaded
		sender, exists = b.contacts[senderJid]
	}

	if !exists {
		return "someone"
	}

	if exists && sender.FullName != "" {
		return sender.FullName
	}

	if exists && sender.PushName != "" {
		return sender.PushName
	}

	if exists && sender.FirstName != "" {
		return sender.FirstName
	}

	return "someone"
}

func (b *Bwhatsapp) GetProfilePicThumb(jid string) (*types.ProfilePictureInfo, error) {
	pjid, _ := types.ParseJID(jid)

	info, err := b.wc.GetProfilePictureInfo(context.Background(), pjid, &whatsmeow.GetProfilePictureParams{
		Preview: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get avatar: %v", err)
	}

	return info, nil
}

func isGroupJid(identifier string) bool {
	return strings.HasSuffix(identifier, "@g.us") ||
		strings.HasSuffix(identifier, "@temp") ||
		strings.HasSuffix(identifier, "@broadcast")
}

func isPrivateJid(identifier string) bool {
	return strings.HasSuffix(identifier, "@s.whatsapp.net")
}

func (b *Bwhatsapp) getDevice() (*store.Device, error) {
	device := &store.Device{}

	// Fix: Add context.Background() as first parameter and waLog.Noop logger
	storeContainer, err := sqlstore.New(context.Background(), "sqlite", "file:"+b.Config.GetString("sessionfile")+".db?_pragma=foreign_keys(1)&_pragma=busy_timeout=10000", waLog.Noop)
	if err != nil {
		return device, fmt.Errorf("failed to connect to database: %v", err)
	}

	// Fix: Add context.Background() as first parameter
	device, err = storeContainer.GetFirstDevice(context.Background())
	if err != nil {
		return device, fmt.Errorf("failed to get device: %v", err)
	}

	return device, nil
}

func (b *Bwhatsapp) getNewReplyContext(parentID string) (*proto.ContextInfo, error) {
	replyInfo, err := b.parseMessageID(parentID)
	if err != nil {
		return nil, err
	}

	sender := fmt.Sprintf("%s@%s", replyInfo.Sender.User, replyInfo.Sender.Server)
	ctx := &proto.ContextInfo{
		StanzaID:      &replyInfo.MessageID,
		Participant:   &sender,
		QuotedMessage: &proto.Message{Conversation: goproto.String("")},
	}

	return ctx, nil
}

func (b *Bwhatsapp) parseMessageID(id string) (*Replyable, error) {
	// No message ID in case action is executed on a message sent before the bridge was started
	// and then the bridge cache doesn't have this message ID mapped
	if id == "" {
		return &Replyable{MessageID: id}, nil
	}

	replyInfo := strings.Split(id, "/")

	if len(replyInfo) == 2 {
		sender, err := types.ParseJID(replyInfo[0])

		if err == nil {
			return &Replyable{
				MessageID: types.MessageID(replyInfo[1]),
				Sender:    sender,
			}, nil
		}
	}

	err := fmt.Errorf("MessageID does not match format of {senderJID}:{messageID} : \"%s\"", id)

	return &Replyable{MessageID: id}, err
}

func getParentIdFromCtx(ci *proto.ContextInfo) string {
	if ci != nil && ci.StanzaID != nil {
		senderJid, err := types.ParseJID(*ci.Participant)

		if err == nil {
			return getMessageIdFormat(senderJid, *ci.StanzaID)
		}
	}

	return ""
}

// addQuotedMessage fills in what a reply says it is replying to.
//
// WhatsApp puts a copy of the quoted message inside the reply itself, so this
// works for any message somebody can reply to, including ones this bridge never
// relayed.
func (b *Bwhatsapp) addQuotedMessage(rmsg *config.Message, ci *proto.ContextInfo) {
	if ci.GetStanzaID() == "" || ci.GetQuotedMessage() == nil {
		return
	}

	rmsg.ParentText = b.quotedText(ci.GetQuotedMessage())

	if sender, err := types.ParseJID(ci.GetParticipant()); err == nil && sender.User != "" {
		rmsg.ParentUsername = b.getQuotedSenderName(sender.ToNonAD())
	}
}

// getQuotedSenderName names the author of a quoted message. The account the
// bridge itself is logged in as is not in its own contact list.
func (b *Bwhatsapp) getQuotedSenderName(sender types.JID) string {
	if b.wc != nil && b.wc.Store != nil {
		device := b.wc.Store
		if (device.ID != nil && sender == device.ID.ToNonAD()) || sender == device.LID.ToNonAD() {
			return device.PushName
		}
	}

	return b.getSenderNameFromJID(sender)
}

// quotedText returns the readable part of a quoted message: its text, else its
// caption, else a short description of what it is.
func (b *Bwhatsapp) quotedText(msg *proto.Message) string {
	msg = unwrapMessage(msg)

	withDescription := func(caption, description string) string {
		if caption != "" {
			return caption
		}

		return description
	}

	switch {
	case msg.GetConversation() != "":
		return msg.GetConversation()
	case msg.GetExtendedTextMessage() != nil:
		etm := msg.GetExtendedTextMessage()
		return b.replaceMentions(etm.GetText(), etm.GetContextInfo())
	case msg.GetImageMessage() != nil:
		image := msg.GetImageMessage()
		return withDescription(b.replaceMentions(image.GetCaption(), image.GetContextInfo()), "[image]")
	case msg.GetVideoMessage() != nil:
		video := msg.GetVideoMessage()
		return withDescription(b.replaceMentions(video.GetCaption(), video.GetContextInfo()), "[video]")
	case msg.GetDocumentMessage() != nil:
		document := msg.GetDocumentMessage()
		return withDescription(b.replaceMentions(document.GetCaption(), document.GetContextInfo()),
			strings.TrimSpace("[document] "+document.GetFileName()))
	case msg.GetAudioMessage() != nil:
		return "[audio message]"
	}

	return ""
}

// unwrapMessage returns the message inside the containers WhatsApp uses for
// disappearing messages, view-once media and documents with a caption.
func unwrapMessage(msg *proto.Message) *proto.Message {
	for {
		var inner *proto.Message

		switch {
		case msg.GetEphemeralMessage().GetMessage() != nil:
			inner = msg.GetEphemeralMessage().GetMessage()
		case msg.GetViewOnceMessage().GetMessage() != nil:
			inner = msg.GetViewOnceMessage().GetMessage()
		case msg.GetViewOnceMessageV2().GetMessage() != nil:
			inner = msg.GetViewOnceMessageV2().GetMessage()
		case msg.GetDocumentWithCaptionMessage().GetMessage() != nil:
			inner = msg.GetDocumentWithCaptionMessage().GetMessage()
		default:
			return msg
		}

		msg = inner
	}
}

// replaceMentions replaces the user mentions in a text with names.
//
// mentions come as telephone numbers and we don't want to expose those to
// other bridges, so replace them with something more meaningful to others
func (b *Bwhatsapp) replaceMentions(text string, ci *proto.ContextInfo) string {
	for _, mentionedJID := range ci.GetMentionedJID() {
		number := strings.SplitN(mentionedJID, "@", 2)[0]
		mention := b.getSenderNotify(types.NewJID(number, types.DefaultUserServer))
		text = strings.Replace(text, "@"+number, "@"+mention, 1)
	}

	return text
}

func getMessageIdFormat(jid types.JID, messageID string) string {
	// we're crafting our own JID str as AD JID format messes with how stuff looks on a webclient
	jidStr := fmt.Sprintf("%s@%s", jid.User, jid.Server)
	return fmt.Sprintf("%s/%s", jidStr, messageID)
}
