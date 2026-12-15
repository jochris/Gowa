package bot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"gowa/internal/bot/event"
	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
)

const (
	defaultMaxSubBots = 10
	pairingTimeout    = 2 * time.Minute
)

type subBotInstance struct {
	phone          string
	requestedBy    string
	startedAt      time.Time
	cfg            *storage.Config
	client         *whatsmeow.Client
	container      *sqlstore.Container
	sentCache      *command.SentCache
	state          *event.ClientState
	stopNodeFilter context.CancelFunc

	connected atomic.Bool
	paired    atomic.Bool

	timerMu      sync.Mutex
	pairingTimer *time.Timer
}

func (sb *subBotInstance) cancelPairingTimer() {
	sb.timerMu.Lock()
	if sb.pairingTimer != nil {
		sb.pairingTimer.Stop()
		sb.pairingTimer = nil
	}
	sb.timerMu.Unlock()
}

func (sb *subBotInstance) closeResources() {
	sb.cancelPairingTimer()
	if sb.state != nil && sb.state.Warmer != nil {
		sb.state.Warmer.Cancel()
	}
	if sb.sentCache != nil {
		sb.sentCache.Stop()
	}
	if sb.client != nil {
		sb.client.Disconnect()
	}
	if sb.stopNodeFilter != nil {
		sb.stopNodeFilter()
	}
	if sb.container != nil {
		util.WarnErr("JadiBot", "Gagal menutup database sub-bot "+sb.phone, sb.container.Close())
	}
}

type SubBotManager struct {
	mainCfg    *storage.Config
	mainClient *whatsmeow.Client
	pool       *event.WorkerPool
	baseDir    string
	maxSubBots int

	mu   sync.RWMutex
	bots map[string]*subBotInstance
}

func NewSubBotManager(mainCfg *storage.Config, mainClient *whatsmeow.Client, pool *event.WorkerPool) *SubBotManager {
	baseDir := "jadibot"
	if filepath.IsAbs(mainCfg.DBPath) {
		baseDir = filepath.Join(filepath.Dir(mainCfg.DBPath), "jadibot")
	}
	maxBots := mainCfg.MaxSubBots
	if maxBots <= 0 {
		maxBots = defaultMaxSubBots
	}
	return &SubBotManager{
		mainCfg:    mainCfg,
		mainClient: mainClient,
		pool:       pool,
		baseDir:    baseDir,
		maxSubBots: maxBots,
		bots:       make(map[string]*subBotInstance),
	}
}

func (m *SubBotManager) MaxSubBots() int {
	return m.maxSubBots
}

// BaseDir returns the directory holding sub-bot sessions.
func (m *SubBotManager) BaseDir() string {
	return m.baseDir
}

// BuildSubConfig builds and saves the config for a sub-bot phone number.
func (m *SubBotManager) BuildSubConfig(phone string) *storage.Config {
	return m.buildSubConfig(phone)
}

// RegisterBot records a sub-bot instance for phone without pairing it.
func (m *SubBotManager) RegisterBot(phone string, cfg *storage.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bots[phone] = &subBotInstance{phone: phone, cfg: cfg, startedAt: time.Now()}
}

func (m *SubBotManager) sessionDir(phone string) string {
	return filepath.Join(m.baseDir, phone)
}

func (m *SubBotManager) sessionDBPath(phone string) string {
	return filepath.Join(m.sessionDir(phone), "data.db")
}

func (m *SubBotManager) sessionConfigPath(phone string) string {
	return filepath.Join(m.sessionDir(phone), "config.json")
}

func (m *SubBotManager) removeSessionFiles(phone string) {
	if phone == "" {
		return
	}
	if err := os.RemoveAll(m.sessionDir(phone)); err != nil {
		util.Warn("JadiBot", "Gagal menghapus sesi %s: %v", phone, err)
	}
}

func (m *SubBotManager) buildSubConfig(phone string) *storage.Config {
	cfgPath := m.sessionConfigPath(phone)
	cfg, err := storage.LoadConfig(cfgPath)
	if err != nil {
		cfg = &storage.Config{
			FilePath: cfgPath,
			IsPublic: true,
			AntiCall: true,
		}
	}

	cfg.BotName = m.mainCfg.BotName
	cfg.Prefix = m.mainCfg.Prefix
	cfg.DBPath = m.sessionDBPath(phone)
	cfg.PhoneNumber = phone
	cfg.LogLevel = m.mainCfg.LogLevel
	cfg.IgnoreOffline = m.mainCfg.IgnoreOffline
	cfg.DeleteReaction = m.mainCfg.DeleteReaction
	cfg.OwnerNumbers = []string{phone}
	cfg.FilePath = cfgPath
	cfg.Validate()
	if err := cfg.Save(); err != nil {
		util.Warn("JadiBot", "Gagal menyimpan config sub-bot: %v", err)
	}

	return cfg
}

func (m *SubBotManager) createInstance(ctx context.Context, phone, requestedBy string) (*subBotInstance, error) {
	if err := os.MkdirAll(m.sessionDir(phone), 0700); err != nil {
		return nil, fmt.Errorf("gagal membuat direktori sesi jadibot: %w", err)
	}

	subCfg := m.buildSubConfig(phone)
	container, err := storage.InitDatabase(ctx, subCfg.DBPath, subCfg.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("gagal inisialisasi database sub-bot: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		util.WarnErr("JadiBot", "Gagal menutup database sub-bot "+phone, container.Close())
		return nil, fmt.Errorf("gagal membuka device store sub-bot: %w", err)
	}

	clientLog := util.NewLogger("SubBot/" + phone)
	client := whatsmeow.NewClient(deviceStore, clientLog)
	client.EnableAutoReconnect = true
	client.AutoTrustIdentity = true
	// History sync must download automatically: it carries the NCT salt and
	// privacy tokens WhatsApp requires for private-chat sends (error 463).
	client.ManualHistorySyncDownload = false
	client.DisableManualHistorySyncReceipt = false

	sentCache := command.NewSentCache()
	state := event.NewClientState("WARMER/" + phone)
	nodeCtx, nodeCancel := context.WithCancel(context.Background())

	sb := &subBotInstance{
		phone:          phone,
		requestedBy:    requestedBy,
		startedAt:      time.Now(),
		cfg:            subCfg,
		client:         client,
		container:      container,
		sentCache:      sentCache,
		state:          state,
		stopNodeFilter: nodeCancel,
	}
	if deviceStore.ID != nil {
		sb.paired.Store(true)
	}

	event.InstallNodeFilter(nodeCtx, client, subCfg, state)
	client.AddEventHandler(event.Handler(event.HandlerOptions{
		Client:    client,
		Config:    subCfg,
		Pool:      m.pool,
		SentCache: sentCache,
		State:     state,
		SubBots:   m,
		IsSubBot:  true,
		SubBotID:  phone,
		OnPairSuccess: func() {
			sb.paired.Store(true)
			sb.cancelPairingTimer()
		},
		OnConnected: func() {
			sb.connected.Store(true)
			if sb.client.Store != nil && sb.client.Store.ID != nil {
				sb.paired.Store(true)
				sb.cancelPairingTimer()
			}
		},
		OnDisconnected: func() {
			sb.connected.Store(false)
		},
		OnLoggedOut: func() {
			sb.connected.Store(false)
			go func() {
				util.WarnErr("JadiBot", "Gagal menghentikan sub-bot "+phone, m.Stop(phone, true))
			}()
		},
		OnReplaced: func() {
			sb.connected.Store(false)
			go func() {
				util.WarnErr("JadiBot", "Gagal menghentikan sub-bot "+phone, m.Stop(phone, false))
			}()
		},
	}))

	return sb, nil
}

func (m *SubBotManager) StartPairing(ctx context.Context, rawPhone, requestedBy string) (string, error) {
	phone := event.CleanPhoneNumber(rawPhone)
	if len(phone) < 9 || len(phone) > 15 {
		return "", fmt.Errorf("format nomor telepon tidak valid: %q", rawPhone)
	}

	if m.mainClient != nil && m.mainClient.Store != nil && m.mainClient.Store.ID != nil {
		if event.CleanPhoneNumber(m.mainClient.Store.ID.User) == phone {
			return "", fmt.Errorf("nomor %s sudah menjadi bot utama", phone)
		}
	}

	m.mu.Lock()
	if existing, exists := m.bots[phone]; exists {
		isConnected := existing.connected.Load()
		m.mu.Unlock()
		if isConnected {
			return "", fmt.Errorf("nomor %s sudah aktif sebagai sub-bot", phone)
		}
		return "", fmt.Errorf("nomor %s sedang dalam proses pairing / menghubungkan, hentikan dulu dengan stopjadibot jika ingin ulang", phone)
	}
	if len(m.bots) >= m.maxSubBots {
		m.mu.Unlock()
		return "", fmt.Errorf("kapasitas sub-bot penuh (%d/%d aktif)", len(m.bots), m.maxSubBots)
	}

	m.bots[phone] = &subBotInstance{phone: phone, requestedBy: requestedBy, startedAt: time.Now()}
	m.mu.Unlock()

	cleanupReserved := func(deleteFiles bool) {
		m.mu.Lock()
		sb, ok := m.bots[phone]
		if ok {
			delete(m.bots, phone)
		}
		m.mu.Unlock()
		if ok && sb != nil {
			sb.closeResources()
		}
		if deleteFiles {
			m.removeSessionFiles(phone)
		}
	}

	m.removeSessionFiles(phone)

	sb, err := m.createInstance(ctx, phone, requestedBy)
	if err != nil {
		cleanupReserved(true)
		return "", err
	}

	m.mu.Lock()
	m.bots[phone] = sb
	m.mu.Unlock()

	pairCtx, pairCancel := context.WithTimeout(ctx, 25*time.Second)
	defer pairCancel()

	readyCh := make(chan struct{}, 1)
	qrWaitID := sb.client.AddEventHandler(func(evt any) {
		if _, ok := evt.(*events.QR); ok {
			select {
			case readyCh <- struct{}{}:
			default:
			}
		}
	})

	if err := sb.client.Connect(); err != nil {
		sb.client.RemoveEventHandler(qrWaitID)
		cleanupReserved(true)
		return "", fmt.Errorf("gagal menghubungkan sub-bot ke server WhatsApp: %w", err)
	}

	select {
	case <-readyCh:
		sb.client.RemoveEventHandler(qrWaitID)
	case <-pairCtx.Done():
		sb.client.RemoveEventHandler(qrWaitID)
		cleanupReserved(true)
		return "", fmt.Errorf("gagal menerima handshake pairing dari server WhatsApp (timeout)")
	}

	code, err := sb.client.PairPhone(pairCtx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		cleanupReserved(true)
		return "", fmt.Errorf("gagal meminta kode pairing: %w", err)
	}

	sb.timerMu.Lock()
	sb.pairingTimer = time.AfterFunc(pairingTimeout, func() {
		if !sb.paired.Load() {
			util.Warn("JadiBot", "Pairing untuk %s kedaluwarsa (tidak ditautkan dalam %v), membersihkan sesi...", phone, pairingTimeout)
			util.WarnErr("JadiBot", "Gagal menghentikan sub-bot "+phone, m.Stop(phone, true))
		}
	})
	sb.timerMu.Unlock()

	formatted := event.FormatPairingCode(code)
	util.Info("JadiBot", "Kode pairing dibuat untuk sub-bot %s (diminta oleh %s)", phone, requestedBy)
	return formatted, nil
}

func (m *SubBotManager) Stop(rawPhone string, deleteSession bool) error {
	phone := event.CleanPhoneNumber(rawPhone)
	if phone == "" {
		return fmt.Errorf("nomor sub-bot tidak valid")
	}

	m.mu.Lock()
	sb, exists := m.bots[phone]
	if exists {
		delete(m.bots, phone)
	}
	m.mu.Unlock()

	if exists && sb != nil {
		sb.closeResources()
	}

	if deleteSession {
		m.removeSessionFiles(phone)
	}

	if !exists && !deleteSession {
		return fmt.Errorf("sub-bot %s tidak ditemukan atau tidak aktif", phone)
	}

	util.Info("JadiBot", "Sub-bot %s dihentikan (hapus sesi: %v)", phone, deleteSession)
	return nil
}

func (m *SubBotManager) List() []command.SubBotInfo {
	m.mu.RLock()
	list := make([]command.SubBotInfo, 0, len(m.bots))
	for _, sb := range m.bots {
		isPub := true
		if sb.cfg != nil {
			isPub = sb.cfg.GetIsPublic()
		}
		list = append(list, command.SubBotInfo{
			Phone:       sb.phone,
			Connected:   sb.connected.Load(),
			Paired:      sb.paired.Load(),
			IsPublic:    isPub,
			StartedAt:   sb.startedAt,
			RequestedBy: sb.requestedBy,
		})
	}
	m.mu.RUnlock()

	sort.Slice(list, func(i, j int) bool {
		return list[i].Phone < list[j].Phone
	})
	return list
}

func (m *SubBotManager) RestoreSaved(ctx context.Context) {
	entries, err := os.ReadDir(m.baseDir)
	if err != nil {
		return
	}

	var phones []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		phone := entry.Name()
		if clean := event.CleanPhoneNumber(phone); clean != phone || len(phone) < 9 {
			continue
		}
		if _, err := os.Stat(m.sessionDBPath(phone)); err == nil {
			phones = append(phones, phone)
		}
	}
	if len(phones) == 0 {
		return
	}

	util.Info("JadiBot", "Menemukan %d sesi sub-bot tersimpan, menyambungkan ulang di latar belakang...", len(phones))

	go func() {
		for idx, phone := range phones {
			if ctx.Err() != nil {
				return
			}
			if idx > 0 {
				select {
				case <-time.After(2 * time.Second):
				case <-ctx.Done():
					return
				}
			}

			m.mu.Lock()
			if len(m.bots) >= m.maxSubBots {
				m.mu.Unlock()
				util.Warn("JadiBot", "Batas max_subbots (%d) tercapai, sisa sesi tidak dipulihkan", m.maxSubBots)
				return
			}
			if _, exists := m.bots[phone]; exists {
				m.mu.Unlock()
				continue
			}
			m.mu.Unlock()

			sb, err := m.createInstance(ctx, phone, "auto-restore")
			if err != nil {
				util.Warn("JadiBot", "Gagal memuat sesi sub-bot %s: %v", phone, err)
				continue
			}

			if sb.client.Store == nil || sb.client.Store.ID == nil {
				util.Warn("JadiBot", "Sesi sub-bot %s belum tertaut, membersihkan file yatim...", phone)
				sb.closeResources()
				m.removeSessionFiles(phone)
				continue
			}

			m.mu.Lock()
			m.bots[phone] = sb
			m.mu.Unlock()

			if err := sb.client.Connect(); err != nil {
				util.Warn("JadiBot", "Gagal menyambungkan ulang sub-bot %s: %v", phone, err)
				util.WarnErr("JadiBot", "Gagal menghentikan sub-bot "+phone, m.Stop(phone, false))
			} else {
				util.Success("JadiBot", "Sub-bot %s berhasil disambungkan kembali.", phone)
			}
		}
	}()
}

func (m *SubBotManager) StopAll() {
	m.mu.Lock()
	instances := make([]*subBotInstance, 0, len(m.bots))
	for k, sb := range m.bots {
		instances = append(instances, sb)
		delete(m.bots, k)
	}
	m.mu.Unlock()

	for _, sb := range instances {
		if sb != nil {
			sb.closeResources()
		}
	}
	if len(instances) > 0 {
		util.Info("JadiBot", "%d sub-bot berhasil dimatikan dengan aman.", len(instances))
	}
}
