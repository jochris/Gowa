package bot

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type clientState struct {
	startTime        time.Time
	isOfflineSyncing atomic.Bool
	connectionTime   time.Time
	connectionTimeMu sync.RWMutex
	warmer           *groupWarmer
}

func newClientState(warmerTag string) *clientState {
	return &clientState{
		startTime: time.Now(),
		warmer:    newGroupWarmer(warmerTag),
	}
}

func (s *clientState) setConnectedNow() {
	s.connectionTimeMu.Lock()
	s.connectionTime = time.Now()
	s.connectionTimeMu.Unlock()
}

func (s *clientState) isOfflineEvent(t time.Time, cfg *storage.Config) bool {
	if cfg == nil || !cfg.IgnoreOffline {
		return false
	}
	s.connectionTimeMu.RLock()
	connT := s.connectionTime
	s.connectionTimeMu.RUnlock()

	if connT.IsZero() {
		connT = s.startTime
	}

	if t.IsZero() {
		return s.isOfflineSyncing.Load()
	}

	return t.Before(connT.Add(-5 * time.Second))
}

func (s *clientState) isOfflineNode(node *waBinary.Node, cfg *storage.Config) bool {
	if cfg == nil || !cfg.IgnoreOffline || node == nil {
		return false
	}
	if _, hasOffline := node.Attrs["offline"]; hasOffline {
		return true
	}
	ag := node.AttrGetter()
	ts := ag.OptionalUnixTime("t")
	if !ts.IsZero() {
		return s.isOfflineEvent(ts, cfg)
	}
	return s.isOfflineSyncing.Load()
}

type ackTask struct {
	ctx   context.Context
	node  *waBinary.Node
	isMsg bool
}

func InstallNodeFilter(stopCtx context.Context, client *whatsmeow.Client, cfg *storage.Config, state *clientState) {
	if stopCtx == nil {
		stopCtx = context.Background()
	}
	if state == nil {
		state = newClientState("WARMER")
	}

	val := reflect.ValueOf(client).Elem()
	field := val.FieldByName("nodeHandlers")
	if !field.IsValid() || field.Kind() != reflect.Map {
		util.Warn("NodeFilter", "Field internal nodeHandlers tidak ditemukan; fast node filter dinonaktifkan")
		return
	}

	writableMap := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
	handlerType := field.Type().Elem()
	internals := client.DangerousInternals()

	ackCh := make(chan ackTask, 4096)
	for i := 0; i < 2; i++ {
		go func() {
			for {
				select {
				case <-stopCtx.Done():
					return
				case task := <-ackCh:
					if task.isMsg {
						if info, err := internals.ParseMessageInfo(task.node); err == nil && info != nil {
							internals.SendMessageReceipt(task.ctx, info, task.node)
							continue
						}
					}
					internals.SendAck(task.ctx, task.node, 0)
				}
			}
		}()
	}

	enqueueAck := func(ctx context.Context, node *waBinary.Node, isMsg bool) {
		select {
		case <-stopCtx.Done():
			return
		case ackCh <- ackTask{ctx: ctx, node: node, isMsg: isMsg}:
		default:
			go func() {
				if isMsg {
					if info, err := internals.ParseMessageInfo(node); err == nil && info != nil {
						internals.SendMessageReceipt(ctx, info, node)
						return
					}
				}
				internals.SendAck(ctx, node, 0)
			}()
		}
	}

	setHandler := func(tag string, fn func(context.Context, *waBinary.Node)) {
		writableMap.SetMapIndex(reflect.ValueOf(tag), reflect.ValueOf(fn).Convert(handlerType))
	}

	setHandler("chatstate", func(ctx context.Context, node *waBinary.Node) {})
	setHandler("presence", func(ctx context.Context, node *waBinary.Node) {})

	setHandler("status", func(ctx context.Context, node *waBinary.Node) {
		enqueueAck(ctx, node, false)
	})

	setHandler("receipt", func(ctx context.Context, node *waBinary.Node) {
		if state.isOfflineNode(node, cfg) {
			enqueueAck(ctx, node, false)
			return
		}
		ag := node.AttrGetter()
		rType := types.ReceiptType(ag.OptionalString("type"))
		if rType != types.ReceiptTypeRetry {
			enqueueAck(ctx, node, false)
			return
		}
		internals.HandleReceipt(ctx, node)
	})

	setHandler("call", func(ctx context.Context, node *waBinary.Node) {
		if state.isOfflineNode(node, cfg) {
			enqueueAck(ctx, node, false)
			return
		}
		internals.HandleCallEvent(ctx, node)
	})

	setHandler("appdata", func(ctx context.Context, node *waBinary.Node) {
		if state.isOfflineNode(node, cfg) {
			enqueueAck(ctx, node, false)
			return
		}
		internals.HandleEncryptedMessage(ctx, node)
	})

	setHandler("notification", func(ctx context.Context, node *waBinary.Node) {
		ag := node.AttrGetter()
		notifType := ag.OptionalString("type")
		switch notifType {
		case "newsletter", "status", "picture", "mex", "server_sync", "account_sync":
			enqueueAck(ctx, node, false)
			return
		}
		if state.isOfflineNode(node, cfg) {
			switch notifType {
			case "encrypt", "link_code_companion_reg", "passkey_prologue_request", "crsc_continuation":
				internals.HandleNotification(ctx, node)
			default:
				enqueueAck(ctx, node, false)
			}
			return
		}
		internals.HandleNotification(ctx, node)
	})

	setHandler("message", func(ctx context.Context, node *waBinary.Node) {
		ag := node.AttrGetter()
		from := ag.OptionalJIDOrEmpty("from")
		if from.Server == types.NewsletterServer || from.Server == types.BroadcastServer {
			enqueueAck(ctx, node, true)
			return
		}
		category := ag.OptionalString("category")
		msgType := ag.OptionalString("type")
		if category == "peer" || msgType == "peer_msg" {
			go internals.HandleEncryptedMessage(ctx, node)
			return
		}
		if state.isOfflineNode(node, cfg) {
			enqueueAck(ctx, node, true)
			return
		}
		internals.HandleEncryptedMessage(ctx, node)
	})
}

type EventHandlerOptions struct {
	Client         *whatsmeow.Client
	Config         *storage.Config
	Pool           *WorkerPool
	SentCache      *command.SentCache
	State          *clientState
	SubBots        command.SubBotManager
	IsSubBot       bool
	SubBotID       string
	OnConnected    func()
	OnDisconnected func()
	OnPairSuccess  func()
	OnLoggedOut    func()
	OnReplaced     func()
}

func EventHandler(opts EventHandlerOptions) func(any) {
	if opts.State == nil {
		opts.State = newClientState("WARMER")
	}

	logPrefix := ""
	if opts.IsSubBot && opts.SubBotID != "" {
		logPrefix = "[SubBot:" + opts.SubBotID + "] "
	}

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
			opts.State.warmer.Schedule(opts.Client, 3*time.Second)

		case *events.PairSuccess:
			util.Success("Auth", "%sPerangkat berhasil ditautkan (%s).", logPrefix, evt.ID.User)
			if opts.OnPairSuccess != nil {
				opts.OnPairSuccess()
			}

		case *events.Connected:
			opts.State.setConnectedNow()
			util.Success("Network", "%sWhatsApp Web WebSocket berhasil terhubung!", logPrefix)
			opts.State.warmer.Schedule(opts.Client, 12*time.Second)
			if opts.OnConnected != nil {
				opts.OnConnected()
			}

		case *events.Disconnected:
			if opts.OnDisconnected != nil {
				opts.OnDisconnected()
			}

		case *events.LoggedOut:
			util.Warn("Session", "%sSesi WhatsApp bot telah di-logout.", logPrefix)
			if opts.OnLoggedOut != nil {
				opts.OnLoggedOut()
			}

		case *events.StreamReplaced:
			util.Warn("Session", "%sSesi WhatsApp digantikan oleh koneksi lain.", logPrefix)
			if opts.OnReplaced != nil {
				opts.OnReplaced()
			}
		}
	}
}

func handleCallOffer(evt *events.CallOffer, client *whatsmeow.Client, cfg *storage.Config, state *clientState) {
	if state.isOfflineEvent(evt.Timestamp, cfg) {
		return
	}
	if cfg != nil && !cfg.GetAntiCall() {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = client.RejectCall(ctx, evt.CallCreator, evt.CallID)
		util.Warn("Call", "Panggilan masuk dari %s otomatis ditolak", evt.CallCreator.User)

		rejectMsg := &waProto.Message{
			Conversation: proto.String("*Pemberitahuan Otomatis:*\nNomor ini adalah bot WhatsApp dan tidak dapat menerima panggilan telepon atau video."),
		}
		_, _ = client.SendMessage(ctx, evt.CallCreator.ToNonAD(), rejectMsg)
	}()
}

func handleCallOfferNotice(evt *events.CallOfferNotice, client *whatsmeow.Client, cfg *storage.Config, state *clientState) {
	if state.isOfflineEvent(evt.Timestamp, cfg) {
		return
	}
}

func handleGroupInfo(evt *events.GroupInfo, client *whatsmeow.Client, cfg *storage.Config, state *clientState, sentCache *command.SentCache) {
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

func handleIncomingMessage(evt *events.Message, opts EventHandlerOptions) {
	client := opts.Client
	cfg := opts.Config
	pool := opts.Pool
	sentCache := opts.SentCache

	if evt.Message == nil || sentCache.Has(evt.Info.ID) {
		return
	}

	if opts.State.isOfflineEvent(evt.Info.Timestamp, cfg) {
		return
	}

	if rx := extractReactionMessage(evt.Message); rx != nil {
		go handleReactionDelete(evt, rx, client, cfg, sentCache)
		return
	}

	rawText := extractMessageText(evt.Message)
	if len(rawText) == 0 {
		return
	}

	ctx := context.Background()
	senderPN, senderNumber, isOwner := resolveSenderInfo(ctx, evt, client, cfg)
	prefix := cfg.GetPrefix()

	groupMuted := false
	if evt.Info.IsGroup && cfg != nil {
		groupMuted = storage.GetGroupStore(cfg.DBPath).Get(evt.Info.Chat.ToNonAD().String()).Muted
	}

	trigger, args, rawArgs, isShortcut, ok := parseCommandInputWithOptions(rawText, prefix, isOwner, opts.IsSubBot)

	if !groupMuted && (cfg.GetIsPublic() || isOwner) {
		isAFKCmd := ok && trigger == "afk"
		handleAFKActivity(ctx, evt, client, cfg, sentCache, senderPN, isAFKCmd)
	}

	if !ok {
		return
	}

	if !cfg.GetIsPublic() && !isOwner {
		util.Warn("Mode", "Perintah %s%s dari %s diabaikan (Mode bot saat ini: Self)", prefix, trigger, senderNumber)
		return
	}

	if groupMuted && !isOwner && !isMuteToggleTrigger(trigger) {
		return
	}

	cmd, found := command.Find(trigger)
	if !found {
		return
	}

	chatIdentifier := evt.Info.Chat.String()
	if !evt.Info.IsGroup {
		chatIdentifier = "Private"
	}

	logPrefix := prefix
	if isShortcut {
		logPrefix = ""
	}
	cmdLogName := logPrefix + trigger
	if opts.IsSubBot && opts.SubBotID != "" {
		cmdLogName = "[Sub:" + opts.SubBotID + "] " + cmdLogName
	}
	util.Command(cmdLogName, senderNumber, chatIdentifier, evt.Info.IsGroup)

	cmdCtx := &command.Context{
		Ctx:       ctx,
		Client:    client,
		Event:     evt,
		Sender:    evt.Info.Sender,
		SenderPN:  senderPN,
		Chat:      evt.Info.Chat,
		IsGroup:   evt.Info.IsGroup,
		IsFromMe:  evt.Info.IsFromMe,
		IsOwner:   isOwner,
		IsSubBot:  opts.IsSubBot,
		SubBotID:  opts.SubBotID,
		Command:   trigger,
		Args:      args,
		RawArgs:   rawArgs,
		BotPrefix: prefix,
		Config:    cfg,
		SentCache: sentCache,
		SubBots:   opts.SubBots,
	}

	go func() {
		_ = cmdCtx.MarkRead()
	}()

	if !pool.Submit(cmd, cmdCtx, trigger) {
		util.Warn("OVERLOAD", "Queue worker penuh, perintah %s dari %s diabaikan", trigger, senderNumber)
	}
}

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
			text := fmt.Sprintf("👋 Selamat datang kembali @%s!\nKamu tidak lagi AFK (durasi: *%s*).", mentionJID.User, dur)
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
			lines = append(lines, fmt.Sprintf("💤 @%s sedang *AFK* (%s lalu)\n• *Alasan:* %s", j.User, dur, entry.Reason))
			mentions = append(mentions, j.String())
		}
	}

	if len(lines) > 0 {
		go sendAFKReply(evt, client, sentCache, strings.Join(lines, "\n\n"), mentions)
	}
}

func extractMessageContextInfo(msg *waProto.Message) *waProto.ContextInfo {
	if msg == nil {
		return nil
	}
	switch {
	case msg.ExtendedTextMessage != nil:
		return msg.ExtendedTextMessage.GetContextInfo()
	case msg.ImageMessage != nil:
		return msg.ImageMessage.GetContextInfo()
	case msg.VideoMessage != nil:
		return msg.VideoMessage.GetContextInfo()
	case msg.DocumentMessage != nil:
		return msg.DocumentMessage.GetContextInfo()
	default:
		return nil
	}
}

func sendAFKReply(evt *events.Message, client *whatsmeow.Client, sentCache *command.SentCache, text string, mentions []string) {
	sendCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var participant *string
	if evt.Info.IsGroup {
		p := evt.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(evt.Info.ID),
				Participant:   participant,
				QuotedMessage: evt.Message,
				MentionedJID:  mentions,
			},
		},
	}

	resp, err := client.SendMessage(sendCtx, evt.Info.Chat.ToNonAD(), msg)
	if err == nil && sentCache != nil && resp.ID != "" {
		sentCache.Add(string(resp.ID))
	}
}

func extractMessageText(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if msg.Conversation != nil {
		return *msg.Conversation
	}
	if msg.ExtendedTextMessage != nil && msg.ExtendedTextMessage.Text != nil {
		return *msg.ExtendedTextMessage.Text
	}
	if msg.ImageMessage != nil && msg.ImageMessage.Caption != nil {
		return *msg.ImageMessage.Caption
	}
	if msg.VideoMessage != nil && msg.VideoMessage.Caption != nil {
		return *msg.VideoMessage.Caption
	}
	if msg.DocumentMessage != nil && msg.DocumentMessage.Caption != nil {
		return *msg.DocumentMessage.Caption
	}
	return ""
}

func resolveSenderInfo(ctx context.Context, evt *events.Message, client *whatsmeow.Client, cfg *storage.Config) (types.JID, string, bool) {
	senderJID := evt.Info.Sender
	senderAlt := evt.Info.SenderAlt

	pnJID := senderJID
	if senderJID.Server == types.HiddenUserServer {
		if senderAlt.Server == types.DefaultUserServer {
			pnJID = senderAlt
		} else if client.Store != nil {
			if alt, err := client.Store.GetAltJID(ctx, senderJID); err == nil && !alt.IsEmpty() && alt.Server == types.DefaultUserServer {
				pnJID = alt
			}
		}
	}

	senderNumber := cleanPhoneNumber(pnJID.User)
	rawSenderUser := cleanPhoneNumber(senderJID.User)
	isOwner := evt.Info.IsFromMe

	if !isOwner && client.Store != nil {
		if client.Store.ID != nil {
			botUser := cleanPhoneNumber(client.Store.ID.User)
			if senderNumber == botUser || rawSenderUser == botUser {
				isOwner = true
			}
		}
		if !client.Store.LID.IsEmpty() {
			botLID := cleanPhoneNumber(client.Store.LID.User)
			if rawSenderUser == botLID || senderNumber == botLID {
				isOwner = true
			}
		}
	}

	if !isOwner {
		for _, num := range cfg.OwnerNumbers {
			cleanOwner := cleanPhoneNumber(num)
			if senderNumber == cleanOwner || rawSenderUser == cleanOwner {
				isOwner = true
				break
			}
		}
	}

	return pnJID, senderNumber, isOwner
}

func parseCommandInput(rawText, prefix string, isOwner bool) (trigger string, args []string, rawArgs string, isShortcut bool, ok bool) {
	return parseCommandInputWithOptions(rawText, prefix, isOwner, false)
}

func parseCommandInputWithOptions(rawText, prefix string, isOwner, isSubBot bool) (trigger string, args []string, rawArgs string, isShortcut bool, ok bool) {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return "", nil, "", false, false
	}

	if isOwner && !isSubBot && strings.HasPrefix(trimmed, "$") {
		cleanText := strings.TrimSpace(trimmed[1:])
		fields := strings.Fields(cleanText)
		return "$", fields, cleanText, true, true
	}

	prefixLen := len(prefix)
	hasPrefix := false
	cleanText := trimmed

	if prefixLen > 0 && strings.HasPrefix(trimmed, prefix) {
		hasPrefix = true
		cleanText = strings.TrimSpace(trimmed[prefixLen:])
	}

	if cleanText == "" {
		return "", nil, "", false, false
	}

	parts := strings.Fields(cleanText)
	if len(parts) == 0 {
		return "", nil, "", false, false
	}

	potentialTrigger := strings.ToLower(parts[0])

	if hasPrefix {
		return potentialTrigger, parts[1:], strings.TrimSpace(cleanText[len(parts[0]):]), false, true
	}

	if isOwner {
		if _, exists := command.Find(potentialTrigger); exists {
			return potentialTrigger, parts[1:], strings.TrimSpace(cleanText[len(parts[0]):]), true, true
		}
	}

	return "", nil, "", false, false
}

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

func isDeleteReaction(reaction, configured string) bool {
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

func resolveReactionTarget(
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
	if !isDeleteReaction(reactionText, cfg.DeleteReaction) {
		return
	}

	key := rx.GetKey()
	if key == nil || key.GetID() == "" {
		return
	}

	ctx := context.Background()
	senderPN, senderNumber, isOwner := resolveSenderInfo(ctx, evt, client, cfg)

	if !cfg.GetIsPublic() && !isOwner {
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

	isBotMessage, targetSender := resolveReactionTarget(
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
