package bdiscord

import (
	"testing"

	"github.com/42wim/matterbridge/bridge"
	"github.com/42wim/matterbridge/bridge/config"
	"github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestHandleEmbed(t *testing.T) {
	testcases := map[string]struct {
		embed  *discordgo.MessageEmbed
		result string
	}{
		"allempty": {
			embed:  &discordgo.MessageEmbed{},
			result: "",
		},
		"one": {
			embed: &discordgo.MessageEmbed{
				Title: "blah",
			},
			result: " embed: blah\n",
		},
		"two": {
			embed: &discordgo.MessageEmbed{
				Title:       "blah",
				Description: "blah2",
			},
			result: " embed: blah - blah2\n",
		},
		"three": {
			embed: &discordgo.MessageEmbed{
				Title:       "blah",
				Description: "blah2",
				URL:         "blah3",
			},
			result: " embed: blah - blah2 - blah3\n",
		},
		"twob": {
			embed: &discordgo.MessageEmbed{
				Description: "blah2",
				URL:         "blah3",
			},
			result: " embed: blah2 - blah3\n",
		},
		"oneb": {
			embed: &discordgo.MessageEmbed{
				URL: "blah3",
			},
			result: " embed: blah3\n",
		},
	}

	for name, tc := range testcases {
		assert.Equalf(t, tc.result, handleEmbed(tc.embed), "Testcases %s", name)
	}
}

func TestAddQuotedMessage(t *testing.T) {
	cfg := config.NewConfigFromString(logrus.New(), []byte("[discord.test]\n"))
	b := &Bdiscord{
		Config: &bridge.Config{Bridge: &bridge.Bridge{
			Account: "discord.test",
			Config:  cfg,
			Log:     logrus.NewEntry(logrus.New()),
		}},
		userMemberMap: map[string]*discordgo.Member{
			"1": {Nick: "Ali", User: &discordgo.User{ID: "1", Username: "ali"}},
		},
	}

	for name, tc := range map[string]struct {
		parent         *discordgo.Message
		text, username string
	}{
		"deleted parent": {},
		"member": {
			parent: &discordgo.Message{
				Content:  "ask <@1>",
				Author:   &discordgo.User{ID: "1", Username: "ali"},
				Mentions: []*discordgo.User{{ID: "1", Username: "ali"}},
			},
			text: "ask @ali", username: "Ali",
		},
		"webhook post": {
			parent: &discordgo.Message{
				Content:   "a notice",
				WebhookID: "9",
				Author:    &discordgo.User{ID: "9", Username: "notifier"},
			},
			text: "a notice", username: "notifier",
		},
		"attachment only": {
			parent: &discordgo.Message{
				Author:      &discordgo.User{ID: "1", Username: "ali"},
				Attachments: []*discordgo.MessageAttachment{{URL: "https://example.com/a.png"}},
			},
			text: "https://example.com/a.png", username: "Ali",
		},
	} {
		t.Run(name, func(t *testing.T) {
			rmsg := config.Message{}
			b.addQuotedMessage(&rmsg, tc.parent, "guild")
			assert.Equal(t, tc.text, rmsg.ParentText)
			assert.Equal(t, tc.username, rmsg.ParentUsername)
		})
	}
}
