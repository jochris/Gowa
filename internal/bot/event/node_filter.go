package event

import (
	"context"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
	"gowa/internal/storage"
	"gowa/internal/util"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

type ClientState struct {
	startTime        time.Time
	isOfflineSyncing atomic.Bool
	connectionTime   time.Time
	connectionTimeMu sync.RWMutex
	Warmer           *groupWarmer
}

func NewClientState(warmerTag string) *ClientState {
	return &ClientState{
		startTime: time.Now(),
		Warmer:    newGroupWarmer(warmerTag),
	}
}

// SetConnectedNow marks the client as connected at the current time.
func (s *ClientState) SetConnectedNow() {
	s.setConnectedNow()
}

// IsOfflineEvent reports whether t falls in the offline-sync window.
func (s *ClientState) IsOfflineEvent(t time.Time, cfg *storage.Config) bool {
	return s.isOfflineEvent(t, cfg)
}

// SetOfflineSyncing sets the offline-sync flag.
func (s *ClientState) SetOfflineSyncing(v bool) {
	s.isOfflineSyncing.Store(v)
}

// IsOfflineSyncing reports the offline-sync flag.
func (s *ClientState) IsOfflineSyncing() bool {
	return s.isOfflineSyncing.Load()
}

func (s *ClientState) setConnectedNow() {
	s.connectionTimeMu.Lock()
	s.connectionTime = time.Now()
	s.connectionTimeMu.Unlock()
}

func (s *ClientState) isOfflineEvent(t time.Time, cfg *storage.Config) bool {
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

func (s *ClientState) isOfflineNode(node *waBinary.Node, cfg *storage.Config) bool {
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

func InstallNodeFilter(stopCtx context.Context, client *whatsmeow.Client, cfg *storage.Config, state *ClientState) {
	if stopCtx == nil {
		stopCtx = context.Background()
	}
	if state == nil {
		state = NewClientState("WARMER")
	}

	val := reflect.ValueOf(client).Elem()
	field := val.FieldByName("nodeHandlers")
	if !field.IsValid() || field.Kind() != reflect.Map {
		util.Warn("NodeFilter", "Field internal nodeHandlers tidak ditemukan; fast node filter dinonaktifkan")
		return
	}

	writableMap := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
	handlerType := field.Type().Elem()
	//lint:ignore SA1019 fast ack path needs whatsmeow internals; no public replacement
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
