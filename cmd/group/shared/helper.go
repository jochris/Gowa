package shared

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gowa/internal/command"

	"go.mau.fi/whatsmeow/types"
)

type GroupAccess struct {
	Info          *types.GroupInfo
	SenderIsAdmin bool
	BotIsAdmin    bool
	BotID         types.JID
	BotLID        types.JID
}

func FetchGroupAccess(ctx *command.Context) (*GroupAccess, error) {
	if !ctx.IsGroup {
		return nil, fmt.Errorf("perintah ini hanya dapat digunakan di dalam grup")
	}

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	gCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	info, err := ctx.Client.GetGroupInfo(gCtx, ctx.Chat)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil info grup: %w", err)
	}

	acc := &GroupAccess{
		Info:          info,
		SenderIsAdmin: ctx.IsOwner,
	}

	if ctx.Client.Store != nil {
		if ctx.Client.Store.ID != nil {
			acc.BotID = ctx.Client.Store.ID.ToNonAD()
		}
		if !ctx.Client.Store.LID.IsEmpty() {
			acc.BotLID = ctx.Client.Store.LID.ToNonAD()
		}
	}

	senderUsers := []string{ctx.Sender.User}
	if !ctx.SenderPN.IsEmpty() && ctx.SenderPN.User != ctx.Sender.User {
		senderUsers = append(senderUsers, ctx.SenderPN.User)
	}

	for _, p := range info.Participants {
		isAdmin := p.IsAdmin || p.IsSuperAdmin
		if !isAdmin {
			continue
		}
		if !acc.SenderIsAdmin && MatchesAnyUser(p, senderUsers...) {
			acc.SenderIsAdmin = true
		}
		if !acc.BotIsAdmin && MatchesAnyUser(p, acc.BotID.User, acc.BotLID.User) {
			acc.BotIsAdmin = true
		}
	}

	return acc, nil
}

func MatchesAnyUser(p types.GroupParticipant, users ...string) bool {
	for _, u := range users {
		if u == "" {
			continue
		}
		if p.JID.User == u || (p.LID.User != "" && p.LID.User == u) || (p.PhoneNumber.User != "" && p.PhoneNumber.User == u) {
			return true
		}
	}
	return false
}

func FindParticipant(info *types.GroupInfo, jid types.JID) (types.GroupParticipant, bool) {
	if info == nil || jid.IsEmpty() {
		return types.GroupParticipant{}, false
	}
	for _, p := range info.Participants {
		if MatchesAnyUser(p, jid.User) {
			return p, true
		}
	}
	return types.GroupParticipant{}, false
}

func CleanGroupPhone(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	s := sb.String()
	if strings.HasPrefix(s, "08") {
		s = "628" + strings.TrimPrefix(s, "08")
	} else if strings.HasPrefix(s, "8") && len(s) >= 9 && len(s) <= 13 {
		s = "62" + s
	}
	return s
}

func ResolveTargetJIDs(ctx *command.Context, info *types.GroupInfo, requirePN bool) []types.JID {
	seen := make(map[string]struct{})
	var targets []types.JID

	addJID := func(j types.JID) {
		j = j.ToNonAD()
		if j.IsEmpty() {
			return
		}
		if requirePN && j.Server == types.HiddenUserServer {
			if p, ok := FindParticipant(info, j); ok && !p.PhoneNumber.IsEmpty() {
				j = p.PhoneNumber.ToNonAD()
			} else if pn, err := ctx.ResolvePN(j); err == nil && !pn.IsEmpty() {
				j = pn.ToNonAD()
			}
		} else if !requirePN && info != nil {
			if p, ok := FindParticipant(info, j); ok && !p.JID.IsEmpty() {
				j = p.JID.ToNonAD()
			}
		}
		key := j.String()
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		targets = append(targets, j)
	}

	ci := ctx.GetContextInfo()
	if ci != nil && len(ci.GetMentionedJID()) > 0 {
		for _, m := range ci.GetMentionedJID() {
			if parsed, err := types.ParseJID(m); err == nil && !parsed.IsEmpty() {
				addJID(parsed)
			}
		}
	}

	if len(targets) == 0 && len(ctx.Args) > 0 {
		for _, arg := range ctx.Args {
			num := CleanGroupPhone(arg)
			if len(num) >= 9 && len(num) <= 15 {
				addJID(types.NewJID(num, types.DefaultUserServer))
			}
		}
	}

	if len(targets) == 0 && ci != nil && ci.GetQuotedMessage() != nil {
		if pStr := ci.GetParticipant(); pStr != "" {
			if parsed, err := types.ParseJID(pStr); err == nil && !parsed.IsEmpty() {
				addJID(parsed)
			}
		}
	}

	return targets
}

func CollectAllMentions(info *types.GroupInfo) []string {
	if info == nil {
		return nil
	}
	mentions := make([]string, 0, len(info.Participants))
	for _, p := range info.Participants {
		j := p.JID.ToNonAD()
		if j.IsEmpty() && !p.PhoneNumber.IsEmpty() {
			j = p.PhoneNumber.ToNonAD()
		}
		if !j.IsEmpty() {
			mentions = append(mentions, j.String())
		}
	}
	return mentions
}
