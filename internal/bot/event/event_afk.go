package event

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"gowa/internal/command"
	"gowa/internal/storage"
	"strings"
	"time"
)

func isMuteToggleTrigger(trigger string) bool {
	switch trigger {
	case "mute", "unmute", "mutegc", "unmutegc":
		return true
	default:
		return false
	}
}

func handleAFKActivity(
	ctx context.Context,
	evt *events.Message,
	client *whatsmeow.Client,
	cfg *storage.Config,
	sentCache *command.SentCache,
	senderPN types.JID,
	isAFKCmd bool,
) {
	if client == nil || cfg == nil || evt == nil {
		return
	}

	store := storage.GetAFKStore(cfg.DBPath)
	senderUser := evt.Info.Sender.ToNonAD().User
	senderPNUser := ""
	if !senderPN.IsEmpty() {
		senderPNUser = senderPN.ToNonAD().User
	}

	if !isAFKCmd {
		if entry, wasAFK := store.Clear(senderUser, senderPNUser); wasAFK {
			dur := storage.FormatAFKDuration(time.Since(entry.Since))
			mentionJID := evt.Info.Sender.ToNonAD()
			text := fmt.Sprintf("*AFK Ended*\n- *User:* @%s\n- *Duration:* %s", mentionJID.User, dur)
			go sendAFKReply(evt, client, sentCache, text, []string{mentionJID.String()})
		}
	}

	if !evt.Info.IsGroup {
		return
	}

	unwrapped := command.UnwrapMessage(evt.Message)
	ci := extractMessageContextInfo(unwrapped)
	if ci == nil {
		return
	}

	var candidates []types.JID
	seen := make(map[string]struct{})
	addCandidate := func(raw string) {
		if raw == "" {
			return
		}
		j, err := types.ParseJID(raw)
		if err != nil || j.IsEmpty() {
			return
		}
		j = j.ToNonAD()
		if j.User == senderUser || (senderPNUser != "" && j.User == senderPNUser) {
			return
		}
		if _, exists := seen[j.User]; exists {
			return
		}
		seen[j.User] = struct{}{}
		candidates = append(candidates, j)
	}

	for _, m := range ci.GetMentionedJID() {
		addCandidate(m)
	}
	if ci.GetQuotedMessage() != nil {
		addCandidate(ci.GetParticipant())
	}

	if len(candidates) == 0 {
		return
	}

	var lines []string
	var mentions []string
	for _, j := range candidates {
		lookupUsers := []string{j.User}
		if j.Server == types.HiddenUserServer && client.Store != nil {
			if alt, err := client.Store.GetAltJID(ctx, j); err == nil && !alt.IsEmpty() {
				lookupUsers = append(lookupUsers, alt.ToNonAD().User)
			}
		}
		if entry, isAFK := store.Lookup(lookupUsers...); isAFK {
			dur := storage.FormatAFKDuration(time.Since(entry.Since))
			lines = append(lines, fmt.Sprintf("*User AFK*\n- *User:* @%s\n- *Reason:* %s\n- *Since:* %s lalu", j.User, entry.Reason, dur))
			mentions = append(mentions, j.String())
		}
	}

	if len(lines) > 0 {
		go sendAFKReply(evt, client, sentCache, strings.Join(lines, "\n\n"), mentions)
	}
}
