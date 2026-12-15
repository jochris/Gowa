package general

import (
	"fmt"
	"strings"

	"gowa/internal/command"
	"gowa/internal/command/linkpreview"
)

func init() {
	command.Register(&command.Command{
		Name:    "menu",
		Cmd:     "menu",
		Categ:   "general",
		Desc:    "Menampilkan daftar perintah bot",
		Alias:   []string{"help"},
		Execute: handleMenu,
	})
}

func handleMenu(ctx *command.Context) error {
	botTitle := "GOWA"
	if ctx.Config != nil && ctx.Config.BotName != "" {
		botTitle = strings.ToUpper(ctx.Config.BotName)
	}

	return linkpreview.Reply(ctx, BuildMenuText(botTitle, ctx.BotPrefix, ctx.IsOwner), linkpreview.LinkPreview{
		URL:             "https://github.com/jochris/Gowa",
		Title:           botTitle,
		Description:     "Daftar perintah bot",
		Thumbnail:       linkpreview.MenuThumbnail,
		InlineThumbnail: linkpreview.MenuThumbnailSmall,
	})
}

// BuildMenuText renders the command list. The owner category is only
// included when isOwner is true, so non-owners never see owner features.
func BuildMenuText(botTitle, prefix string, isOwner bool) string {
	categories := command.GetCategories()
	if !isOwner {
		visible := categories[:0]
		for _, cat := range categories {
			if !strings.EqualFold(cat, "owner") {
				visible = append(visible, cat)
			}
		}
		categories = visible
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("*%s - Command List*\n\n", botTitle))

	for i, cat := range categories {
		catTitle := cat
		if runes := []rune(cat); len(runes) > 0 {
			catTitle = strings.ToUpper(string(runes[:1])) + strings.ToLower(string(runes[1:]))
		}
		sb.WriteString(fmt.Sprintf("*%s*\n", catTitle))
		cmds := command.GetByCategory(cat)
		for _, cmd := range cmds {
			firstAlias := ""
			if !strings.Contains(cmd.Cmd, "/") && len(cmd.Alias) > 0 {
				for _, a := range cmd.Alias {
					clean := strings.TrimPrefix(a, ".")
					if !strings.EqualFold(clean, cmd.Cmd) {
						firstAlias = fmt.Sprintf(" _(%s%s)_", prefix, clean)
						break
					}
				}
			}

			if strings.HasPrefix(cmd.Cmd, "$") {
				sb.WriteString(fmt.Sprintf("- `%s <cmd>`%s\n", cmd.Cmd, firstAlias))
			} else {
				sb.WriteString(fmt.Sprintf("- `%s%s`%s\n", prefix, cmd.Cmd, firstAlias))
			}
		}
		if i < len(categories)-1 {
			sb.WriteString("\n")
		}
	}

	return strings.TrimSpace(sb.String())
}
