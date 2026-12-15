package event

import (
	"context"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"
	"strings"
	"time"
)

func extractReactionMessage(msg *waProto.Message) *waProto.ReactionMessage {
	if msg == nil {
		return nil
	}
	if rx := msg.GetReactionMessage(); rx != nil {
		return rx
	}
	if ep := msg.GetEphemeralMessage(); ep != nil && ep.GetMessage() != nil {
		return extractReactionMessage(ep.GetMessage())
	}
	if vo := msg.GetViewOnceMessage(); vo != nil && vo.GetMessage() != nil {
		return extractReactionMessage(vo.GetMessage())
	}
	if vom := msg.GetViewOnceMessageV2(); vom != nil && vom.GetMessage() != nil {
		return extractReactionMessage(vom.GetMessage())
	}
	return nil
}

func IsDeleteReaction(reaction, configured string) bool {
	if reaction == "" {
		return false
	}
	if configured == "" {
		configured = "❌"
	}
	if reaction == configured {
		return true
	}
	if strings.EqualFold(reaction, configured) {
		return true
	}
	configuredClean := strings.TrimSpace(strings.ToLower(configured))
	if configuredClean == "x" || configured == "❌" || configured == "✖️" {
		if reaction == "❌" || reaction == "✖️" || strings.ToLower(reaction) == "x" {
			return true
		}
	}
	return false
}

func ResolveReactionTarget(
	isGroup, eventFromMe, keyFromMe bool,
	keyParticipant string,
	senderJID, chatJID, ownID, ownLID types.JID,
) (isBotMessage bool, targetSender types.JID) {
	if !isGroup {
		if eventFromMe {
			isBotMessage = keyFromMe
		} else {
			isBotMessage = !keyFromMe
		}
		if isBotMessage {
			return true, types.EmptyJID
		}
		return false, chatJID.ToNonAD()
	}

	if eventFromMe && keyFromMe {
		return true, types.EmptyJID
	}

	if keyParticipant != "" {
		if parsed, err := types.ParseJID(keyParticipant); err == nil && !parsed.IsEmpty() {
			u := parsed.User
			if (ownID.User != "" && u == ownID.User) || (ownLID.User != "" && u == ownLID.User) {
				return true, types.EmptyJID
			}
			return false, parsed.ToNonAD()
		}
	}

	if !eventFromMe && keyFromMe {
		return false, senderJID.ToNonAD()
	}

	return false, types.EmptyJID
}

func handleReactionDelete(
	evt *events.Message,
	rx *waProto.ReactionMessage,
	client *whatsmeow.Client,
	cfg *storage.Config,
	sentCache *command.SentCache,
) {
	reactionText := rx.GetText()
	if !IsDeleteReaction(reactionText, cfg.DeleteReaction) {
		return
	}

	key := rx.GetKey()
	if key == nil || key.GetID() == "" {
		return
	}

	ctx := context.Background()
	senderPN, senderNumber, isOwner := resolveSenderInfo(ctx, evt, client, cfg)

	trustedGroup := evt.Info.IsGroup && cfg.IsTrustedGroup(evt.Info.Chat.ToNonAD().String())
	if !cfg.GetIsPublic() && !isOwner && !trustedGroup {
		util.Warn("Mode", "Reaksi delete dari %s diabaikan (Mode bot: Self)", senderNumber)
		return
	}

	targetID := types.MessageID(key.GetID())

	var ownID, ownLID types.JID
	if client.Store != nil {
		if client.Store.ID != nil {
			ownID = client.Store.ID.ToNonAD()
		}
		if !client.Store.LID.IsEmpty() {
			ownLID = client.Store.LID.ToNonAD()
		}
	}

	isBotMessage, targetSender := ResolveReactionTarget(
		evt.Info.IsGroup,
		evt.Info.IsFromMe,
		key.GetFromMe(),
		key.GetParticipant(),
		evt.Info.Sender,
		evt.Info.Chat,
		ownID,
		ownLID,
	)

	if !isBotMessage && !isOwner {
		isAdmin := false
		if evt.Info.IsGroup {
			gCtx, gCancel := context.WithTimeout(ctx, 10*time.Second)
			defer gCancel()
			if groupInfo, err := client.GetGroupInfo(gCtx, evt.Info.Chat); err == nil {
				senderUsers := []string{evt.Info.Sender.User}
				if !senderPN.IsEmpty() && senderPN.User != evt.Info.Sender.User {
					senderUsers = append(senderUsers, senderPN.User)
				}
				for _, p := range groupInfo.Participants {
					if !p.IsAdmin && !p.IsSuperAdmin {
						continue
					}
					for _, u := range senderUsers {
						if u != "" && (p.JID.User == u || (p.LID.User != "" && p.LID.User == u) || (p.PhoneNumber.User != "" && p.PhoneNumber.User == u)) {
							isAdmin = true
							break
						}
					}
					if isAdmin {
						break
					}
				}
			}
		}
		if !isAdmin {
			util.Warn("Delete", "Pengguna %s bukan admin/owner, tidak diizinkan menghapus pesan orang lain", senderNumber)
			return
		}
	}

	revokeMsg := client.BuildRevoke(evt.Info.Chat, targetSender, targetID)
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	resp, err := client.SendMessage(sendCtx, evt.Info.Chat.ToNonAD(), revokeMsg)
	if err != nil {
		util.Warn("Delete", "Gagal menghapus pesan %s via reaksi: %v", targetID, err)
		return
	}

	if sentCache != nil && resp.ID != "" {
		sentCache.Add(string(resp.ID))
	}
	util.Success("Delete", "Pesan %s berhasil dihapus via reaksi %s oleh %s", targetID, reactionText, senderNumber)
}
