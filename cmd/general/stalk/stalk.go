package stalk

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"gowa/cmd/general/getpp"
	"gowa/internal/command"
	"gowa/internal/util"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

func init() {
	command.Register(&command.Command{
		Name:    "stalk",
		Cmd:     "stalk",
		Categ:   "general",
		Desc:    "Stalk profil WhatsApp lengkap (Info, LID, Bio, Devices, Bisnis)",
		Alias:   []string{"infor", "whois", "stalkwa", "profile", "infowa"},
		Execute: handleStalk,
	})
}

type stalkSession struct {
	ctx *command.Context
	c   context.Context

	targetJID      types.JID
	targetPN       types.JID
	targetLID      types.JID
	targetPushName string
	queryJID       types.JID

	userInfo    *types.UserInfo
	bizProfile  *types.BusinessProfile
	groupInfo   *types.GroupInfo
	picInfo     *types.ProfilePictureInfo
	contactInfo types.ContactInfo
	commonGID   types.JID

	inGroup      bool
	isSuperAdmin bool
	isAdmin      bool
	groupName    string
	targetNumber string
	devices      []types.JID
	imgData      []byte
}

func handleStalk(ctx *command.Context) error {
	ctx.Typing()
	c := ctx.Ctx
	if c == nil {
		c = context.Background()
	}
	s := &stalkSession{ctx: ctx, c: c}
	if err := s.resolveTarget(); err != nil {
		return err
	}
	s.fetchProfile()
	return s.formatAndSend()
}

func (s *stalkSession) resolveTarget() error {

	ci := s.ctx.GetContextInfo()

	if len(s.ctx.Args) > 0 {
		if ci != nil && len(ci.GetMentionedJID()) > 0 {
			for _, m := range ci.GetMentionedJID() {
				if parsed, err := types.ParseJID(m); err == nil && !parsed.IsEmpty() {
					s.targetJID = parsed.ToNonAD()
					break
				}
			}
		}

		if s.targetJID.IsEmpty() {
			raw := strings.TrimSpace(s.ctx.RawArgs)
			if strings.Contains(raw, "@lid") {
				if parsed, err := types.ParseJID(raw); err == nil && !parsed.IsEmpty() {
					s.targetJID = parsed.ToNonAD()
					s.targetLID = s.targetJID
				}
			} else if strings.Contains(raw, "@s.whatsapp.net") {
				if parsed, err := types.ParseJID(raw); err == nil && !parsed.IsEmpty() {
					s.targetJID = parsed.ToNonAD()
					s.targetPN = s.targetJID
				}
			} else {
				num := getpp.CleanNumber(raw)
				if len(num) >= 8 {
					chkCtx, chkCancel := context.WithTimeout(s.c, 15*time.Second)
					defer chkCancel()

					resp, err := s.ctx.Client.IsOnWhatsApp(chkCtx, []string{"+" + num})
					if err != nil {
						return s.ctx.Reply("❌ Gagal memeriksa nomor di WhatsApp: " + err.Error())
					}
					if len(resp) == 0 || !resp[0].IsIn {
						return s.ctx.Reply(fmt.Sprintf("❌ Nomor +%s tidak terdaftar di WhatsApp.", num))
					}
					if !resp[0].JID.IsEmpty() {
						s.targetPN = resp[0].JID.ToNonAD()
					} else {
						s.targetPN = types.NewJID(num, types.DefaultUserServer)
					}
					s.targetJID = s.targetPN
				} else {
					return s.ctx.Reply(fmt.Sprintf("❌ Format nomor tidak valid.\n\n*Cara Penggunaan:*\n- Reply pesan target: `%sstalk`\n- Tag pengguna: `%sstalk @user`\n- Masukkan nomor: `%sstalk 628xxxxxxxx`\n- Profil sendiri: `%sstalk`", s.ctx.BotPrefix, s.ctx.BotPrefix, s.ctx.BotPrefix, s.ctx.BotPrefix))
				}
			}
		}
	} else if ci != nil && ci.GetQuotedMessage() != nil {
		pStr := ci.GetParticipant()
		if pStr != "" {
			if parsed, err := types.ParseJID(pStr); err == nil && !parsed.IsEmpty() {
				s.targetJID = parsed.ToNonAD()
			}
		} else if !s.ctx.IsGroup {
			s.targetJID = s.ctx.Chat.ToNonAD()
		}
	}

	if s.targetJID.IsEmpty() {
		s.targetJID = s.ctx.Sender.ToNonAD()
		if !s.ctx.SenderPN.IsEmpty() {
			s.targetPN = s.ctx.SenderPN.ToNonAD()
		}
		s.targetPushName = s.ctx.Event.Info.PushName
	}

	if s.targetJID.Server == types.HiddenUserServer {
		s.targetLID = s.targetJID
		if s.targetPN.IsEmpty() {
			if pn, err := s.ctx.ResolvePN(s.targetLID); err == nil && !pn.IsEmpty() {
				s.targetPN = pn.ToNonAD()
			}
		}
	} else if s.targetJID.Server == types.DefaultUserServer {
		s.targetPN = s.targetJID
		if s.targetLID.IsEmpty() {
			if lid, err := s.ctx.ResolveLID(s.targetPN); err == nil && !lid.IsEmpty() {
				s.targetLID = lid.ToNonAD()
			}
		}
	}

	s.queryJID = s.targetJID
	if !s.targetPN.IsEmpty() {
		s.queryJID = s.targetPN
	}

	return nil
}

func (s *stalkSession) fetchProfile() {
	var wg sync.WaitGroup
	if s.ctx.IsGroup {
		s.commonGID = s.ctx.Chat.ToNonAD()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		qCtx, qCancel := context.WithTimeout(s.c, 15*time.Second)
		defer qCancel()

		infoMap, err := s.ctx.Client.GetUserInfo(qCtx, []types.JID{s.queryJID})
		if err == nil && infoMap != nil {
			if u, ok := infoMap[s.queryJID]; ok {
				s.userInfo = &u
			} else if !s.targetPN.IsEmpty() {
				if u, ok := infoMap[s.targetPN]; ok {
					s.userInfo = &u
				}
			} else if !s.targetLID.IsEmpty() {
				if u, ok := infoMap[s.targetLID]; ok {
					s.userInfo = &u
				}
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		bCtx, bCancel := context.WithTimeout(s.c, 10*time.Second)
		defer bCancel()

		biz, err := s.ctx.Client.GetBusinessProfile(bCtx, s.queryJID)
		if err == nil && biz != nil {
			s.bizProfile = biz
		} else if !s.targetPN.IsEmpty() && s.targetPN != s.queryJID {
			if biz, err := s.ctx.Client.GetBusinessProfile(bCtx, s.targetPN); err == nil && biz != nil {
				s.bizProfile = biz
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		reqCtx, reqCancel := context.WithTimeout(s.c, 15*time.Second)
		defer reqCancel()

		fetchPic := func(jid types.JID) *types.ProfilePictureInfo {
			info, err := s.ctx.Client.GetProfilePictureInfo(reqCtx, jid, &whatsmeow.GetProfilePictureParams{
				Preview:   false,
				CommonGID: s.commonGID,
			})
			if err == nil && info != nil && info.URL != "" {
				return info
			}
			info, err = s.ctx.Client.GetProfilePictureInfo(reqCtx, jid, &whatsmeow.GetProfilePictureParams{
				Preview:   true,
				CommonGID: s.commonGID,
			})
			if err == nil && info != nil && info.URL != "" {
				return info
			}
			return nil
		}

		pic := fetchPic(s.queryJID)
		if pic == nil && !s.targetPN.IsEmpty() && s.targetPN != s.queryJID {
			pic = fetchPic(s.targetPN)
		}
		if pic == nil && !s.targetLID.IsEmpty() && s.targetLID != s.queryJID {
			pic = fetchPic(s.targetLID)
		}
		s.picInfo = pic
	}()

	if s.ctx.IsGroup {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gCtx, gCancel := context.WithTimeout(s.c, 10*time.Second)
			defer gCancel()

			g, err := s.ctx.Client.GetGroupInfo(gCtx, s.ctx.Chat)
			if err == nil && g != nil {
				s.groupInfo = g
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		if s.ctx.Client.Store != nil && s.ctx.Client.Store.Contacts != nil {
			cCtx, cCancel := context.WithTimeout(s.c, 5*time.Second)
			defer cCancel()

			ct, err := s.ctx.Client.Store.Contacts.GetContact(cCtx, s.queryJID)
			if err == nil && ct.Found {
				s.contactInfo = ct
			} else if !s.targetPN.IsEmpty() {
				if ct, err := s.ctx.Client.Store.Contacts.GetContact(cCtx, s.targetPN); err == nil && ct.Found {
					s.contactInfo = ct
				}
			}
		}
	}()

	wg.Wait()

	if s.userInfo != nil {
		if s.targetLID.IsEmpty() && !s.userInfo.LID.IsEmpty() {
			s.targetLID = s.userInfo.LID.ToNonAD()
		}
	}

	if s.groupInfo != nil {
		s.groupName = s.groupInfo.GroupName.Name
		for _, p := range s.groupInfo.Participants {
			match := false
			if !s.targetPN.IsEmpty() && (p.PhoneNumber == s.targetPN || p.JID == s.targetPN) {
				match = true
			} else if !s.targetLID.IsEmpty() && (p.LID == s.targetLID || p.JID == s.targetLID) {
				match = true
			} else if !s.targetJID.IsEmpty() && (p.JID == s.targetJID || p.PhoneNumber == s.targetJID || p.LID == s.targetJID) {
				match = true
			}

			if match {
				s.inGroup = true
				s.isSuperAdmin = p.IsSuperAdmin
				s.isAdmin = p.IsAdmin
				if s.targetPN.IsEmpty() && !p.PhoneNumber.IsEmpty() {
					s.targetPN = p.PhoneNumber.ToNonAD()
				}
				if s.targetLID.IsEmpty() && !p.LID.IsEmpty() {
					s.targetLID = p.LID.ToNonAD()
				}
				if s.targetPushName == "" && p.DisplayName != "" {
					s.targetPushName = p.DisplayName
				}
				if !s.targetLID.IsEmpty() && !s.targetPN.IsEmpty() {
					go s.ctx.Client.StoreLIDPNMapping(context.Background(), s.targetLID, s.targetPN)
				}
				break
			}
		}
	}

	if s.targetPushName == "" && s.contactInfo.PushName != "" {
		s.targetPushName = s.contactInfo.PushName
	}
	if s.targetPushName == "" && s.userInfo != nil && s.userInfo.VerifiedName != nil && s.userInfo.VerifiedName.Details != nil {
		s.targetPushName = s.userInfo.VerifiedName.Details.GetVerifiedName()
	}

	s.targetNumber = ""
	if !s.targetPN.IsEmpty() {
		s.targetNumber = s.targetPN.User
	} else if s.targetJID.Server == types.DefaultUserServer {
		s.targetNumber = s.targetJID.User
	}

	if s.userInfo != nil && len(s.userInfo.Devices) > 0 {
		s.devices = s.userInfo.Devices
	} else {
		devCtx, devCancel := context.WithTimeout(s.c, 5*time.Second)
		defer devCancel()
		if devs, err := s.ctx.Client.GetUserDevicesContext(devCtx, []types.JID{s.queryJID}); err == nil {
			s.devices = devs
		}
	}

	if s.picInfo != nil && s.picInfo.URL != "" {
		dlCtx, dlCancel := context.WithTimeout(s.c, 15*time.Second)
		defer dlCancel()
		req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, s.picInfo.URL, nil)
		if err == nil {
			httpResp, err := util.SharedHTTPClient(15 * time.Second).Do(req)
			if err == nil {
				defer httpResp.Body.Close()
				if httpResp.StatusCode == http.StatusOK {
					if data, err := io.ReadAll(httpResp.Body); err == nil && len(data) > 0 {
						s.imgData = data
					}
				}
			}
		}
	}

}

func (s *stalkSession) formatAndSend() error {
	var sb strings.Builder
	sb.WriteString("*WhatsApp Profile Info*\n\n")

	if s.targetNumber != "" {
		sb.WriteString(fmt.Sprintf("- *Tag:* @%s\n", s.targetNumber))
	} else if !s.targetLID.IsEmpty() {
		sb.WriteString(fmt.Sprintf("- *Tag LID:* @%s\n", s.targetLID.User))
	} else {
		sb.WriteString(fmt.Sprintf("- *Tag JID:* @%s\n", s.targetJID.User))
	}

	if s.targetPushName != "" {
		sb.WriteString(fmt.Sprintf("- *Push Name:* %s\n", s.targetPushName))
	}

	if s.contactInfo.FullName != "" {
		sb.WriteString(fmt.Sprintf("- *Nama Kontak:* %s\n", s.contactInfo.FullName))
	}

	if s.targetNumber != "" {
		sb.WriteString(fmt.Sprintf("- *Nomor HP:* %s\n", formatStalkNumber(s.targetNumber)))
		sb.WriteString(fmt.Sprintf("- *JID Phone:* %s@s.whatsapp.net\n", s.targetNumber))
	}

	if !s.targetLID.IsEmpty() {
		sb.WriteString(fmt.Sprintf("- *JID LID:* %s\n", s.targetLID.String()))
	}

	isBusiness := s.bizProfile != nil || (s.userInfo != nil && s.userInfo.VerifiedName != nil)
	isVerified := s.userInfo != nil && s.userInfo.VerifiedName != nil
	isBot := s.targetJID.IsBot() || (!s.targetPN.IsEmpty() && s.targetPN.IsBot())

	accountType := "WhatsApp Standar (Personal)"
	if isVerified {
		accountType = "WhatsApp Business (Terverifikasi ✅)"
	} else if isBusiness {
		accountType = "WhatsApp Business"
	}
	sb.WriteString(fmt.Sprintf("- *Tipe Akun:* %s\n", accountType))

	if isBot {
		sb.WriteString("- *Status Bot:* Ya (Official Bot)\n")
	}

	userBio := ""
	if s.userInfo != nil {
		userBio = strings.TrimSpace(s.userInfo.Status)
	}
	if userBio != "" {
		sb.WriteString(fmt.Sprintf("- *Bio / About:* %s\n", userBio))
	}

	if s.targetNumber != "" {
		country, flag := getStalkCountry(s.targetNumber)
		operator := getStalkOperator(s.targetNumber)
		sb.WriteString(fmt.Sprintf("- *Negara:* %s %s\n", flag, country))
		if operator != "" {
			sb.WriteString(fmt.Sprintf("- *Provider:* %s\n", operator))
		}
		sb.WriteString(fmt.Sprintf("- *Direct Chat:* https://wa.me/%s\n", s.targetNumber))
	}

	if len(s.devices) > 0 {
		primaryCount := 0
		companionCount := 0
		var devDetails []string
		for _, dev := range s.devices {
			if dev.Device == 0 {
				primaryCount++
				devDetails = append(devDetails, "Ponsel Utama (#0)")
			} else {
				companionCount++
				devDetails = append(devDetails, fmt.Sprintf("Web/Desktop (#%d)", dev.Device))
			}
		}
		sb.WriteString(fmt.Sprintf("- *Multi-Device:* %d Perangkat Aktif (%d Ponsel Utama, %d Web/Desktop)\n", len(s.devices), primaryCount, companionCount))
		if len(devDetails) > 0 {
			sb.WriteString(fmt.Sprintf("- *Sesi Perangkat:* %s\n", strings.Join(devDetails, ", ")))
		}
	}

	if s.ctx.IsGroup {
		roleStr := "Anggota"
		if s.isSuperAdmin {
			roleStr = "👑 Pembuat Grup / Super Admin"
		} else if s.isAdmin {
			roleStr = "🛡️ Admin Grup"
		} else if !s.inGroup {
			roleStr = "Bukan Anggota Grup"
		}

		if s.groupName != "" {
			sb.WriteString(fmt.Sprintf("- *Grup:* %s (Jabatan: %s)\n", s.groupName, roleStr))
		} else {
			sb.WriteString(fmt.Sprintf("- *Jabatan Grup:* %s\n", roleStr))
		}
	}

	if isBusiness && s.bizProfile != nil {
		sb.WriteString("\n*Profil Bisnis*\n")
		if len(s.bizProfile.Categories) > 0 {
			var catNames []string
			for _, cat := range s.bizProfile.Categories {
				if cat.Name != "" {
					catNames = append(catNames, cat.Name)
				}
			}
			if len(catNames) > 0 {
				sb.WriteString(fmt.Sprintf("- *Kategori:* %s\n", strings.Join(catNames, ", ")))
			}
		}

		if s.bizProfile.ProfileOptions != nil {
			if desc, ok := s.bizProfile.ProfileOptions["description"]; ok && strings.TrimSpace(desc) != "" {
				sb.WriteString(fmt.Sprintf("- *Deskripsi:* %s\n", strings.TrimSpace(desc)))
			}
		}

		if s.bizProfile.Email != "" {
			sb.WriteString(fmt.Sprintf("- *Email:* %s\n", s.bizProfile.Email))
		}
		if s.bizProfile.Address != "" {
			sb.WriteString(fmt.Sprintf("- *Alamat:* %s\n", s.bizProfile.Address))
		}

		if s.bizProfile.ProfileOptions != nil {
			var sites []string
			for k, v := range s.bizProfile.ProfileOptions {
				val := strings.TrimSpace(v)
				if val == "" {
					continue
				}
				if strings.Contains(strings.ToLower(k), "website") || strings.HasPrefix(val, "http://") || strings.HasPrefix(val, "https://") {
					sites = append(sites, val)
				}
			}
			if len(sites) > 0 {
				sort.Strings(sites)
				sb.WriteString(fmt.Sprintf("- *Website:* %s\n", strings.Join(sites, ", ")))
			}
		}

		if s.bizProfile.BusinessHoursTimeZone != "" {
			sb.WriteString(fmt.Sprintf("- *Zona Waktu:* %s\n", s.bizProfile.BusinessHoursTimeZone))
		}
	}

	reportText := strings.TrimSpace(sb.String())

	mentionJID := ""
	if s.targetNumber != "" {
		mentionJID = s.targetNumber + "@s.whatsapp.net"
	} else if !s.targetLID.IsEmpty() {
		mentionJID = s.targetLID.String()
	} else {
		mentionJID = s.targetJID.String()
	}

	if len(s.imgData) > 0 {
		return s.ctx.ReplyImage(s.imgData, "image/jpeg", reportText, mentionJID)
	}

	return s.ctx.ReplyWithMentions(reportText, mentionJID)
}

func formatStalkNumber(num string) string {
	if strings.HasPrefix(num, "62") && len(num) >= 10 {
		if len(num) == 10 {
			return fmt.Sprintf("+62 %s-%s", num[2:5], num[5:])
		} else if len(num) == 11 {
			return fmt.Sprintf("+62 %s-%s-%s", num[2:5], num[5:8], num[8:])
		} else if len(num) == 12 {
			return fmt.Sprintf("+62 %s-%s-%s", num[2:5], num[5:9], num[9:])
		} else if len(num) >= 13 {
			return fmt.Sprintf("+62 %s-%s-%s", num[2:5], num[5:9], num[9:])
		}
	}
	return "+" + num
}

func getStalkOperator(num string) string {
	if !strings.HasPrefix(num, "62") || len(num) < 5 {
		return ""
	}
	prefix4 := num[:5]
	switch prefix4 {
	case "62811", "62812", "62813", "62821", "62822", "62823", "62851", "62852", "62853":
		return "Telkomsel (by.U / simPATI / Halo)"
	case "62814", "62815", "62816", "62855", "62856", "62857", "62858":
		return "Indosat Ooredoo Hutchison (IM3)"
	case "62817", "62818", "62819", "62859", "62877", "62878":
		return "XL Axiata"
	case "62831", "62832", "62833", "62838":
		return "AXIS (XL Axiata)"
	case "62895", "62896", "62897", "62898", "62899":
		return "Tri / 3 (IOH)"
	case "62881", "62882", "62883", "62884", "62885", "62886", "62887", "62888", "62889":
		return "Smartfren"
	case "62828":
		return "Net1 Indonesia"
	default:
		return "Provider Seluler Indonesia"
	}
}

func getStalkCountry(num string) (country string, flag string) {
	if strings.HasPrefix(num, "62") {
		return "Indonesia (+62)", "🇮🇩"
	} else if strings.HasPrefix(num, "60") {
		return "Malaysia (+60)", "🇲🇾"
	} else if strings.HasPrefix(num, "65") {
		return "Singapura (+65)", "🇸🇬"
	} else if strings.HasPrefix(num, "66") {
		return "Thailand (+66)", "🇹🇭"
	} else if strings.HasPrefix(num, "63") {
		return "Filipina (+63)", "🇵🇭"
	} else if strings.HasPrefix(num, "1") {
		return "Amerika Serikat / Kanada (+1)", "🇺🇸"
	} else if strings.HasPrefix(num, "44") {
		return "Inggris Raya (+44)", "🇬🇧"
	} else if strings.HasPrefix(num, "81") {
		return "Jepang (+81)", "🇯🇵"
	} else if strings.HasPrefix(num, "82") {
		return "Korea Selatan (+82)", "🇰🇷"
	} else if strings.HasPrefix(num, "86") {
		return "China (+86)", "🇨🇳"
	} else if strings.HasPrefix(num, "91") {
		return "India (+91)", "🇮🇳"
	} else if strings.HasPrefix(num, "966") {
		return "Arab Saudi (+966)", "🇸🇦"
	} else if strings.HasPrefix(num, "971") {
		return "Uni Emirat Arab (+971)", "🇦🇪"
	} else if strings.HasPrefix(num, "7") {
		return "Rusia / Kazakhstan (+7)", "🇷🇺"
	} else if strings.HasPrefix(num, "61") {
		return "Australia (+61)", "🇦🇺"
	} else if strings.HasPrefix(num, "49") {
		return "Jerman (+49)", "🇩🇪"
	} else if strings.HasPrefix(num, "33") {
		return "Prancis (+33)", "🇫🇷"
	} else if strings.HasPrefix(num, "55") {
		return "Brasil (+55)", "🇧🇷"
	} else if strings.HasPrefix(num, "90") {
		return "Turki (+90)", "🇹🇷"
	}
	return "Internasional", "🌐"
}
