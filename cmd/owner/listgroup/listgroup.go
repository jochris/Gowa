package listgroup

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"gowa/internal/command"
	"gowa/internal/storage"
)

func init() {
	command.Register(&command.Command{
		Name:    "listgroup",
		Cmd:     "listgroup",
		Categ:   "owner",
		Desc:    "Menampilkan daftar semua grup yang diikuti bot (Khusus Owner)",
		Alias:   []string{"listgc", "listgrup", "groups"},
		Execute: handleListGroup,
	})
}

func handleListGroup(ctx *command.Context) error {
	if !ctx.IsOwner {
		return nil
	}

	ctx.Typing()

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()

	groups, err := ctx.Client.GetJoinedGroups(reqCtx)
	if err != nil {
		return ctx.Reply("*Error:* Gagal mengambil daftar grup: " + err.Error())
	}
	if len(groups) == 0 {
		return ctx.Reply("*Group List*\n\nBelum ada grup terdaftar.")
	}

	sort.Slice(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].GroupName.Name) < strings.ToLower(groups[j].GroupName.Name)
	})

	groupStore := storage.GetGroupStore(ctx.Config.DBPath)
	totalMembers := 0

	var sb strings.Builder
	sb.WriteString("*Group List*\n\n")

	for i, g := range groups {
		name := strings.TrimSpace(g.GroupName.Name)
		if name == "" {
			name = g.JID.User
		}
		memberCount := len(g.Participants)
		if memberCount == 0 {
			memberCount = g.ParticipantCount
		}
		totalMembers += memberCount

		settings := groupStore.Get(g.JID.ToNonAD().String())
		var flags []string
		if settings.Muted {
			flags = append(flags, "muted")
		}
		if settings.Welcome {
			flags = append(flags, "welcome")
		}

		sb.WriteString(fmt.Sprintf("%d. *%s*\n", i+1, name))
		sb.WriteString(fmt.Sprintf("   - *Members:* %d\n", memberCount))
		sb.WriteString(fmt.Sprintf("   - *JID:* `%s`\n", g.JID.ToNonAD().String()))
		if len(flags) > 0 {
			sb.WriteString(fmt.Sprintf("   - *Status:* `%s`\n", strings.Join(flags, ", ")))
		}
	}

	sb.WriteString(fmt.Sprintf("\n- *Total Groups:* %d\n- *Total Members:* %d", len(groups), totalMembers))
	return ctx.Reply(strings.TrimSpace(sb.String()))
}
