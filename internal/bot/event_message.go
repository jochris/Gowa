package bot

import (
	"context"
	"go.mau.fi/whatsmeow/types/events"
	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"
)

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

	command.RememberSticker(evt.Info.Chat.String(), evt.Message)

	if rx := extractReactionMessage(evt.Message); rx != nil {
		go handleReactionDelete(evt, rx, client, cfg, sentCache)
		return
	}

	rawText := ExtractMessageText(evt.Message)
	if btnText, btnKind := extractButtonResponse(evt.Message); btnText != "" {
		util.Info("button-response", "%s chat=%s sender=%s text=%s", btnKind, evt.Info.Chat.String(), evt.Info.Sender.ToNonAD().String(), btnText)
	}

	ctx := context.Background()
	senderPN, senderNumber, isOwner := resolveSenderInfo(ctx, evt, client, cfg)
	if len(rawText) == 0 {
		return
	}
	prefix := cfg.GetPrefix()

	groupMuted := false
	if evt.Info.IsGroup && cfg != nil {
		groupMuted = storage.GetGroupStore(cfg.DBPath).Get(evt.Info.Chat.ToNonAD().String()).Muted
	}

	parsed := ParseCommandInputDetailed(rawText, prefix, isOwner, opts.IsSubBot)
	trigger, args, rawArgs, isShortcut, ok := parsed.Trigger, parsed.Args, parsed.RawArgs, parsed.IsShortcut, parsed.OK

	trustedGroup := evt.Info.IsGroup && cfg.IsTrustedGroup(evt.Info.Chat.ToNonAD().String())
	if !groupMuted && (cfg.GetIsPublic() || isOwner || trustedGroup) {
		isAFKCmd := ok && trigger == "afk"
		handleAFKActivity(ctx, evt, client, cfg, sentCache, senderPN, isAFKCmd)
	}

	if !ok {
		return
	}

	if !cfg.GetIsPublic() && !isOwner && !trustedGroup {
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
		Ctx:                ctx,
		Client:             client,
		Event:              evt,
		Sender:             evt.Info.Sender,
		SenderPN:           senderPN,
		Chat:               evt.Info.Chat,
		IsGroup:            evt.Info.IsGroup,
		IsFromMe:           evt.Info.IsFromMe,
		IsOwner:            isOwner,
		IsSubBot:           opts.IsSubBot,
		SubBotID:           opts.SubBotID,
		Command:            trigger,
		Args:               args,
		RawArgs:            rawArgs,
		OriginalText:       rawText,
		TriggerKind:        parsed.Kind,
		BotPrefix:          prefix,
		Config:             cfg,
		SentCache:          sentCache,
		SubBots:            opts.SubBots,
		LastStickerMessage: command.LastSticker(evt.Info.Chat.String()),
	}

	go func() {
		util.WarnErr("Message", "Gagal menandai pesan terbaca", cmdCtx.MarkRead())
	}()

	if !pool.Submit(cmd, cmdCtx, trigger) {
		util.Warn("OVERLOAD", "Queue worker penuh, perintah %s dari %s diabaikan", trigger, senderNumber)
	}
}
