package event

import (
	"context"
	"fmt"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"
	"strings"
	"time"
)

type HandlerOptions struct {
	Client         *whatsmeow.Client
	Config         *storage.Config
	Pool           *WorkerPool
	SentCache      *command.SentCache
	State          *ClientState
	SubBots        command.SubBotManager
	IsSubBot       bool
	SubBotID       string
	OnConnected    func()
	OnDisconnected func()
	OnPairSuccess  func()
	OnLoggedOut    func()
	OnReplaced     func()
}

func Handler(opts HandlerOptions) func(any) {
	if opts.State == nil {
		opts.State = NewClientState("WARMER")
	}

	logPrefix := ""
	if opts.IsSubBot && opts.SubBotID != "" {
		logPrefix = "[SubBot:" + opts.SubBotID + "] "
	}
	presence := newClientPresenceKeeper(opts.Client, logPrefix)

	return func(rawEvt any) {
		switch evt := rawEvt.(type) {
		case *events.Message:
			handleIncomingMessage(evt, opts)

		case *events.CallOffer:
			handleCallOffer(evt, opts.Client, opts.Config, opts.State)

		case *events.CallOfferNotice:
			handleCallOfferNotice(evt, opts.Client, opts.Config, opts.State)

		case *events.GroupInfo:
			handleGroupInfo(evt, opts.Client, opts.Config, opts.State, opts.SentCache)

		case *events.OfflineSyncPreview:
			opts.State.isOfflineSyncing.Store(true)
			if evt.Messages > 0 {
				util.Info("Sync", "%sMelewati %d pesan offline/lama dari server WhatsApp...", logPrefix, evt.Messages)
			}

		case *events.OfflineSyncCompleted:
			opts.State.isOfflineSyncing.Store(false)
			util.Success("Sync", "%sSinkronisasi offline selesai (%d total event). Bot siap memproses pesan realtime.", logPrefix, evt.Count)
			opts.State.Warmer.Schedule(opts.Client, 3*time.Second)

		case *events.PairSuccess:
			util.Success("Auth", "%sPerangkat berhasil ditautkan (%s).", logPrefix, evt.ID.User)
			if opts.OnPairSuccess != nil {
				opts.OnPairSuccess()
			}

		case *events.Connected:
			util.RecordConnect()
			opts.State.setConnectedNow()
			util.Success("Network", "%sWhatsApp Web WebSocket berhasil terhubung!", logPrefix)
			presence.Start()
			opts.State.Warmer.Schedule(opts.Client, 12*time.Second)
			if opts.OnConnected != nil {
				opts.OnConnected()
			}

		case *events.Disconnected:
			presence.Stop()
			util.RecordDisconnect()
			if opts.OnDisconnected != nil {
				opts.OnDisconnected()
			}

		case *events.LoggedOut:
			presence.Stop()
			util.Warn("Session", "%sSesi WhatsApp bot telah di-logout.", logPrefix)
			if opts.OnLoggedOut != nil {
				opts.OnLoggedOut()
			}

		case *events.StreamReplaced:
			presence.Stop()
			util.Warn("Session", "%sSesi WhatsApp digantikan oleh koneksi lain.", logPrefix)
			if opts.OnReplaced != nil {
				opts.OnReplaced()
			}
		}
	}
}

func handleCallOffer(evt *events.CallOffer, client *whatsmeow.Client, cfg *storage.Config, state *ClientState) {
	if state.isOfflineEvent(evt.Timestamp, cfg) {
		return
	}
	if cfg != nil && !cfg.GetAntiCall() {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		util.WarnErr("Call", "Gagal menolak panggilan dari "+evt.CallCreator.User, client.RejectCall(ctx, evt.CallCreator, evt.CallID))
		util.Warn("Call", "Panggilan masuk dari %s otomatis ditolak", evt.CallCreator.User)

		rejectMsg := &waProto.Message{
			Conversation: proto.String("*Pemberitahuan Otomatis:*\nNomor ini adalah bot WhatsApp dan tidak dapat menerima panggilan telepon atau video."),
		}
		if _, err := client.SendMessage(ctx, evt.CallCreator.ToNonAD(), rejectMsg); err != nil {
			util.Warn("Call", "Gagal mengirim pesan penolakan panggilan ke %s: %v", evt.CallCreator.User, err)
		}
	}()
}

func handleCallOfferNotice(evt *events.CallOfferNotice, client *whatsmeow.Client, cfg *storage.Config, state *ClientState) {
	if state.isOfflineEvent(evt.Timestamp, cfg) {
		return
	}
}

func handleGroupInfo(evt *events.GroupInfo, client *whatsmeow.Client, cfg *storage.Config, state *ClientState, sentCache *command.SentCache) {
	if state.isOfflineEvent(evt.Timestamp, cfg) {
		return
	}

	if len(evt.Join) > 0 {
		util.Info("Group", "%d anggota baru bergabung ke grup %s", len(evt.Join), evt.JID.User)
	}
	if len(evt.Leave) > 0 {
		util.Info("Group", "%d anggota keluar dari grup %s", len(evt.Leave), evt.JID.User)
	}
	if len(evt.Promote) > 0 {
		util.Info("Group", "%d anggota dipromosikan jadi admin di grup %s", len(evt.Promote), evt.JID.User)
	}
	if len(evt.Demote) > 0 {
		util.Info("Group", "%d admin diturunkan jadi anggota di grup %s", len(evt.Demote), evt.JID.User)
	}

	if client == nil || cfg == nil || (len(evt.Join) == 0 && len(evt.Leave) == 0) {
		return
	}

	settings := storage.GetGroupStore(cfg.DBPath).Get(evt.JID.ToNonAD().String())
	if !settings.Welcome {
		return
	}

	go sendGroupWelcomeOrLeave(evt, client, settings, sentCache)
}

func sendGroupWelcomeOrLeave(evt *events.GroupInfo, client *whatsmeow.Client, settings storage.GroupSettings, sentCache *command.SentCache) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	groupName := evt.JID.User
	memberCount := 0
	if info, err := client.GetGroupInfo(ctx, evt.JID); err == nil && info != nil {
		if info.GroupName.Name != "" {
			groupName = info.GroupName.Name
		}
		memberCount = len(info.Participants)
	}

	formatAndSend := func(jids []types.JID, customTpl, defaultTpl string) {
		if len(jids) == 0 {
			return
		}
		var mentions []string
		var tags []string
		for _, j := range jids {
			nonAD := j.ToNonAD()
			mentions = append(mentions, nonAD.String())
			tags = append(tags, "@"+nonAD.User)
		}

		tpl := strings.TrimSpace(customTpl)
		if tpl == "" {
			tpl = defaultTpl
		}

		text := strings.ReplaceAll(tpl, "{user}", strings.Join(tags, ", "))
		text = strings.ReplaceAll(text, "{group}", groupName)
		text = strings.ReplaceAll(text, "{count}", fmt.Sprintf("%d", memberCount))

		msg := &waProto.Message{
			ExtendedTextMessage: &waProto.ExtendedTextMessage{
				Text: proto.String(text),
				ContextInfo: &waProto.ContextInfo{
					MentionedJID: mentions,
				},
			},
		}

		resp, err := client.SendMessage(ctx, evt.JID.ToNonAD(), msg)
		if err == nil && sentCache != nil && resp.ID != "" {
			sentCache.Add(string(resp.ID))
		}
	}

	if len(evt.Join) > 0 {
		formatAndSend(evt.Join, settings.WelcomeText, "👋 Selamat datang {user} di *{group}*!\nTotal anggota sekarang: {count}")
	}
	if len(evt.Leave) > 0 {
		formatAndSend(evt.Leave, settings.GoodbyeText, "👋 Sampai jumpa {user}, terima kasih sudah bergabung di *{group}*.")
	}
}
