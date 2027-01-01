package group

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"sync"

	"auric/plugins/core"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// slinkall deletes every link posted in a group, including links posted
// by admins. The group's own invite link is exempt. It is enabled by
// default and can be toggled per group with .slinkall on|off.

var slinkallLinkRegex = regexp.MustCompile(`(?i)(https?://|www\.|chat\.whatsapp\.com/|wa\.me/|t\.me/)[^\s]+`)

var (
	slinkallTableOnce sync.Once
	slinkallInviteMu  sync.Mutex
	slinkallInvites   = make(map[string]string)
)

func slinkallEnsureTable() bool {
	if core.SettingsDB == nil {
		return false
	}
	slinkallTableOnce.Do(func() {
		_, _ = core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS slinkall_groups (
			group_jid TEXT PRIMARY KEY,
			enabled INTEGER NOT NULL DEFAULT 1
		)`)
	})
	return true
}

func slinkallEnabled(groupJID string) bool {
	if !slinkallEnsureTable() {
		return true
	}
	var enabled int
	err := core.SettingsDB.QueryRow(
		`SELECT enabled FROM slinkall_groups WHERE group_jid = ?`, groupJID,
	).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return true // default on
	}
	if err != nil {
		return true
	}
	return enabled != 0
}

func slinkallSetEnabled(groupJID string, enabled bool) error {
	if !slinkallEnsureTable() {
		return errors.New("settings database not ready")
	}
	value := 0
	if enabled {
		value = 1
	}
	_, err := core.SettingsDB.Exec(
		`INSERT INTO slinkall_groups (group_jid, enabled) VALUES (?, ?)
		 ON CONFLICT(group_jid) DO UPDATE SET enabled = excluded.enabled`,
		groupJID, value,
	)
	return err
}

func init() {
	core.Register(&core.Command{
		Pattern:  "slinkall",
		IsGroup:  true,
		IsAdmin:  true,
		Category: "group",
		Func:     slinkallCmd,
	})
	core.RegisterModerationHook(slinkallHook)
}

func slinkallCmd(ctx *core.Context) error {
	groupJID := ctx.Event.Info.Chat.String()
	arg := ""
	if len(ctx.Args) > 0 {
		arg = strings.ToLower(ctx.Args[0])
	}
	switch arg {
	case "on":
		if err := slinkallSetEnabled(groupJID, true); err != nil {
			return ctx.Reply("Failed to enable slinkall.")
		}
		return ctx.Reply("*Slinkall:* on - all links will be deleted, including from admins. This group's own invite link is exempt.")
	case "off":
		if err := slinkallSetEnabled(groupJID, false); err != nil {
			return ctx.Reply("Failed to disable slinkall.")
		}
		return ctx.Reply("*Slinkall:* off")
	case "":
		state := "off"
		if slinkallEnabled(groupJID) {
			state = "on"
		}
		return ctx.Reply("*Slinkall:* " + state + "\nUsage: .slinkall on|off")
	default:
		return ctx.Reply("Usage: .slinkall on|off")
	}
}

func slinkallOwnInvite(client *whatsmeow.Client, chat types.JID) string {
	key := chat.String()
	slinkallInviteMu.Lock()
	code, ok := slinkallInvites[key]
	slinkallInviteMu.Unlock()
	if ok {
		return code
	}
	link, err := client.GetGroupInviteLink(context.Background(), chat, false)
	if err != nil || link == "" {
		return ""
	}
	code = link
	if i := strings.LastIndex(link, "/"); i >= 0 {
		code = link[i+1:]
	}
	slinkallInviteMu.Lock()
	slinkallInvites[key] = code
	slinkallInviteMu.Unlock()
	return code
}

func slinkallHook(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe || !evt.Info.IsGroup {
		return
	}
	text := core.ExtractText(evt)
	if text == "" || !slinkallLinkRegex.MatchString(text) {
		return
	}
	if !slinkallEnabled(evt.Info.Chat.String()) {
		return
	}
	// The group's own invite link is exempt; strip it and only delete
	// when another link remains.
	cleaned := text
	if code := slinkallOwnInvite(client, evt.Info.Chat); code != "" {
		for _, own := range []string{
			"https://chat.whatsapp.com/" + code,
			"http://chat.whatsapp.com/" + code,
			"chat.whatsapp.com/" + code,
		} {
			cleaned = strings.ReplaceAll(cleaned, own, "")
		}
	}
	if !slinkallLinkRegex.MatchString(cleaned) {
		return
	}
	// No admin exemption: links from admins are deleted too. The bot
	// itself must be an admin to revoke other people's messages.
	info, err := core.GetCachedGroupInfo(client, evt.Info.Chat)
	if err != nil || info == nil || client.Store.ID == nil {
		return
	}
	if !core.BotIsAdmin(info.Participants, core.OwnerPhone, client.Store.ID.User) {
		return
	}
	core.RevokeMsg(client, evt.Info.Chat, evt.Info.Sender, evt.Info.ID)
}
