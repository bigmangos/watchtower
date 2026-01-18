package notify

import (
	"testing"

	shoutrrrTypes "github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	notifyConfig "github.com/nicholas-fedor/watchtower/internal/settings/config/notify"
)

type testWechatSender struct {
	message string
}

func (s *testWechatSender) Send(message string) error {
	s.message = message

	return nil
}

func TestNewNotifier_Wechat(t *testing.T) {
	t.Parallel()

	cfg := notifyConfig.Notify{
		Level:       "info",
		LegacyTypes: []string{"wechat"},
		Legacy: notifyConfig.Legacy{
			WechatParams: "corp-id,corp-secret,user-id,42",
		},
	}

	notifier, err := NewNotifier(newTestLogger(t), cfg)
	require.NoError(t, err)
	assert.Equal(t, []string{"wechat"}, notifier.GetNames())
	assert.NotNil(t, notifier.wechat)
}

func TestNewNotifier_WechatRequiresParams(t *testing.T) {
	t.Parallel()

	notifier, err := NewNotifier(newTestLogger(t), notifyConfig.Notify{
		Level:       "info",
		LegacyTypes: []string{"wechat"},
	})
	require.ErrorContains(t, err, "notification-wechat-params")
	assert.Nil(t, notifier)
}

func TestSendMessage_Wechat(t *testing.T) {
	t.Parallel()

	sender := &testWechatSender{}
	notifier := &Notifier{
		sender:   &mockRouter{},
		params:   &shoutrrrTypes.Params{},
		wechat:   sender,
		localLog: newTestLogger(t),
	}

	sendMessage(notifier, "Watchtower updates")

	assert.Equal(t, "Watchtower updates", sender.message)
}
