package owner

import (
	"auric/plugins/core"
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type autoJoinState struct {
	Group   bool `json:"group"`
	Status  bool `json:"status"`
	Channel bool `json:"channel"`
}

var (
	autoJoinMu    sync.Mutex
	autoJoinSeen  = map[string]bool{}
	autoJoinMenus = map[string]types.MessageID{}
	inviteLinkRe  = regexp.MustCompile(`chat\.whatsapp\.com/([A-Za-z0-9]{10,})`)
)

func loadAutoJoin() autoJoinState {
	var s autoJoinState
	if data, err := os.ReadFile("autojoin.json"); err == nil {
		json.Unmarshal(data, &s)
	}
	return s
}

func saveAutoJoin(s autoJoinState) {
	data, _ := json.Marshal(s)
	os.WriteFile("autojoin.json", data, 0644)
}

func onOff(v bool) string {
	if v {
		return "ON"
	}
	return "OFF"
}

func sendAutoJoinMenu(client *whatsmeow.Client, chat types.JID) {
	s := loadAutoJoin()
	body := "✦ ── 𝐀𝐔𝐑𝐈𝐂 𝐁𝐎𝐓 ── ✦\n     𝐀𝐔𝐓𝐎 𝐉𝐎𝐈𝐍\n✦ ─────────────── ✦\nGroup   ➜ " + onOff(s.Group) + "\nStatus  ➜ " + onOff(s.Status) + "\nChannel ➜ " + onOff(s.Channel) + "\n✦ ─────────────── ✦"
	im := ajInteractive(body, []*waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton{
		ajButton("quick_reply", map[string]string{"display_text": "Group Auto Join: " + onOff(s.Group), "id": "autojoin_group"}),
		ajButton("quick_reply", map[string]string{"display_text": "Status Auto Join: " + onOff(s.Status), "id": "autojoin_status"}),
		ajButton("quick_reply", map[string]string{"display_text": "Channel Auto Join: " + onOff(s.Channel), "id": "autojoin_channel"}),
	})
	msg := &waProto.Message{DocumentWithCaptionMessage: &waProto.FutureProofMessage{Message: &waProto.Message{InteractiveMessage: im}}}
	extra := whatsmeow.SendRequestExtra{AdditionalNodes: &[]waBinary.Node{ajBizNode()}, Timeout: core.SendTimeout}
	if resp, err := client.SendMessage(context.Background(), chat, msg, extra); err == nil {
		autoJoinMu.Lock()
		autoJoinMenus[chat.String()] = resp.ID
		autoJoinMu.Unlock()
	} else {
		client.SendMessage(context.Background(), chat, &waProto.Message{Conversation: proto.String(body + "\n\n.autojoin group\n.autojoin status\n.autojoin channel")})
	}
}

func toggleAutoJoin(kind string) {
	autoJoinMu.Lock()
	defer autoJoinMu.Unlock()
	s := loadAutoJoin()
	switch kind {
	case "group":
		s.Group = !s.Group
	case "status":
		s.Status = !s.Status
	case "channel":
		s.Channel = !s.Channel
	}
	saveAutoJoin(s)
}

func buttonID(evt *events.Message) string {
	if r := evt.Message.GetInteractiveResponseMessage(); r != nil {
		if nf := r.GetNativeFlowResponseMessage(); nf != nil {
			var p map[string]string
			if json.Unmarshal([]byte(nf.GetParamsJSON()), &p) == nil {
				return p["id"]
			}
		}
	}
	if r := evt.Message.GetTemplateButtonReplyMessage(); r != nil {
		return r.GetSelectedID()
	}
	if r := evt.Message.GetButtonsResponseMessage(); r != nil {
		return r.GetSelectedButtonID()
	}
	return ""
}

func joinInviteLinks(client *whatsmeow.Client, text string) {
	for _, m := range inviteLinkRe.FindAllStringSubmatch(text, -1) {
		code := m[1]
		autoJoinMu.Lock()
		seen := autoJoinSeen[code]
		autoJoinSeen[code] = true
		autoJoinMu.Unlock()
		if seen {
			continue
		}
		go func(code string) {
			time.Sleep(2 * time.Second)
			client.JoinGroupWithLink(context.Background(), code)
		}(code)
	}
}

func autoJoinHook(client *whatsmeow.Client, evt *events.Message) {
	if id := buttonID(evt); strings.HasPrefix(id, "autojoin_") {
		if isSudo, isOwner := core.IsSenderSudoOrOwner(evt); isSudo || isOwner || evt.Info.IsFromMe || (client.Store.ID != nil && (evt.Info.Sender.User == client.Store.ID.User || evt.Info.SenderAlt.User == client.Store.ID.User)) {
			toggleAutoJoin(strings.TrimPrefix(id, "autojoin_"))
			sendAutoJoinMenu(client, evt.Info.Chat)
		}
		return
	}
	text := core.ExtractText(evt)
	for _, kind := range []string{"group", "status", "channel"} {
		label := strings.Title(kind) + " Auto Join:"
		if strings.HasPrefix(text, label) {
			if isSudo, isOwner := core.IsSenderSudoOrOwner(evt); isSudo || isOwner || evt.Info.IsFromMe || (client.Store.ID != nil && (evt.Info.Sender.User == client.Store.ID.User || evt.Info.SenderAlt.User == client.Store.ID.User)) {
				toggleAutoJoin(kind)
				sendAutoJoinMenu(client, evt.Info.Chat)
			}
			return
		}
	}
	if evt.Info.IsFromMe && evt.Info.Chat.Server != types.NewsletterServer {
		return
	}
	s := loadAutoJoin()
	if text == "" {
		return
	}
	switch {
	case evt.Info.Chat == types.StatusBroadcastJID:
		if s.Status {
			joinInviteLinks(client, text)
		}
	case evt.Info.Chat.Server == types.GroupServer:
		if s.Group {
			joinInviteLinks(client, text)
		}
	case evt.Info.Chat.Server == types.NewsletterServer:
		if s.Channel {
			joinInviteLinks(client, text)
		}
	}
}

func init() {
	core.RegisterMessageHook(autoJoinHook)
	core.RegisterStatusHook(autoJoinHook)
	core.Register(&core.Command{
		Pattern:  "autojoin",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			kind := strings.ToLower(strings.TrimSpace(ctx.Text))
			if kind == "group" || kind == "status" || kind == "channel" {
				toggleAutoJoin(kind)
			}
			sendAutoJoinMenu(ctx.Client, ctx.Event.Info.Chat)
			return nil
		},
	})
}
func ajBizNode() waBinary.Node {
	return waBinary.Node{Tag: "biz", Attrs: waBinary.Attrs{}, Content: []waBinary.Node{{Tag: "interactive", Attrs: waBinary.Attrs{"type": "native_flow", "v": "1"}, Content: []waBinary.Node{{Tag: "native_flow", Attrs: waBinary.Attrs{"v": "9", "name": "mixed"}}}}}}
}

func ajButton(name string, params map[string]string) *waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton {
	raw, _ := json.Marshal(params)
	return &waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton{Name: proto.String(name), ButtonParamsJSON: proto.String(string(raw))}
}

func ajInteractive(body string, buttons []*waProto.InteractiveMessage_NativeFlowMessage_NativeFlowButton) *waProto.InteractiveMessage {
	msgVersion := int32(1)
	return &waProto.InteractiveMessage{Body: &waProto.InteractiveMessage_Body{Text: proto.String(body)}, InteractiveMessage: &waProto.InteractiveMessage_NativeFlowMessage_{NativeFlowMessage: &waProto.InteractiveMessage_NativeFlowMessage{Buttons: buttons, MessageVersion: &msgVersion}}}
}
