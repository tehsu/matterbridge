package btelegram

import (
	"testing"

	"github.com/42wim/matterbridge/bridge"
	"github.com/42wim/matterbridge/bridge/config"
	tgbotapi "github.com/matterbridge/telegram-bot-api/v6"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestQuotingFillsInParent(t *testing.T) {
	for name, tc := range map[string]struct {
		settings string
		text     string
	}{
		"quote disabled": {"QuoteDisable=true", "write it up"},
		"quote enabled":  {"QuoteDisable=false", "write it up (re @ali: the flyer)"},
	} {
		t.Run(name, func(t *testing.T) {
			b := &Btelegram{Config: &bridge.Config{Bridge: &bridge.Bridge{
				Account: "telegram.test",
				Config:  config.NewConfigFromString(logrus.New(), []byte("[telegram.test]\n"+tc.settings+"\n")),
			}}}
			rmsg := config.Message{Text: "write it up"}
			b.handleQuoting(&rmsg, &tgbotapi.Message{ReplyToMessage: &tgbotapi.Message{
				Caption: "the flyer",
				From:    &tgbotapi.User{UserName: "ali"},
			}})

			assert.Equal(t, tc.text, rmsg.Text)
			assert.Equal(t, "the flyer", rmsg.ParentText)
			assert.Equal(t, "ali", rmsg.ParentUsername)
		})
	}
}
