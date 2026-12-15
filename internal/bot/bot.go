package bot

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"gowa/internal/command"
	"gowa/internal/storage"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/store/sqlstore"
)

type Bot struct {
	Config         *storage.Config
	Client         *whatsmeow.Client
	Container      *sqlstore.Container
	Pool           *WorkerPool
	SentCache      *command.SentCache
	State          *ClientState
	SubBots        *SubBotManager
	stopNodeFilter context.CancelFunc
}

func New(cfg *storage.Config) (*Bot, error) {
	ctx := context.Background()

	util.SetLogLevel(cfg.LogLevel)

	container, err := storage.InitDatabase(ctx, cfg.DBPath, cfg.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("inisialisasi database gagal: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		util.WarnErr("Shutdown", "Gagal menutup database", container.Close())
		return nil, fmt.Errorf("gagal mendapatkan device store: %w", err)
	}

	clientLog := util.NewLogger("Whatsmeow")
	client := whatsmeow.NewClient(deviceStore, clientLog)

	client.EnableAutoReconnect = true
	client.AutoTrustIdentity = true
	// History sync must download automatically: it carries the NCT salt and
	// privacy tokens WhatsApp requires for private-chat sends (error 463).
	client.ManualHistorySyncDownload = false
	client.DisableManualHistorySyncReceipt = false

	debug.SetGCPercent(60)

	pool := NewWorkerPool(128)
	sentCache := command.NewSentCache()
	state := NewClientState("WARMER")
	subBots := NewSubBotManager(cfg, client, pool)

	nodeFilterCtx, nodeFilterCancel := context.WithCancel(context.Background())
	InstallNodeFilter(nodeFilterCtx, client, cfg, state)
	client.AddEventHandler(EventHandler(EventHandlerOptions{
		Client:    client,
		Config:    cfg,
		Pool:      pool,
		SentCache: sentCache,
		State:     state,
		SubBots:   subBots,
	}))

	return &Bot{
		Config:         cfg,
		Client:         client,
		Container:      container,
		Pool:           pool,
		SentCache:      sentCache,
		State:          state,
		SubBots:        subBots,
		stopNodeFilter: nodeFilterCancel,
	}, nil
}

// Logout unlinks the saved WhatsApp session so the next start pairs fresh.
// Used to re-pair when the current session missed its initial history sync
// (and therefore the NCT salt / privacy tokens needed for private sends).
func (b *Bot) Logout() error {
	defer func() {
		util.WarnErr("Shutdown", "Gagal menutup database", b.Container.Close())
	}()
	if b.Client.Store.ID == nil {
		util.Info("Logout", "Tidak ada sesi WhatsApp tersimpan")
		return nil
	}
	if err := b.Client.Connect(); err != nil {
		return fmt.Errorf("gagal menyambungkan: %w", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for !b.Client.IsConnected() && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.Client.Logout(ctx); err != nil {
		return err
	}
	util.Success("Logout", "Sesi WhatsApp berhasil di-logout, siap pairing ulang")
	return nil
}

func (b *Bot) Start() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				util.Info("Health", "Bot hidup | RSS %s | Goroutines %d | Uptime %s", util.GetProcessRSS(), runtime.NumGoroutine(), util.GetUptimeFormatted())
				runtime.GC()
				debug.FreeOSMemory()
			case <-ctx.Done():
				return
			}
		}
	}()

	if b.Client.Store.ID == nil {
		if err := b.handlePairing(ctx); err != nil {
			return err
		}
	} else {
		util.Info("Session", "Sesi tersimpan ditemukan, menyambungkan kembali ke WhatsApp...")
		if err := b.Client.Connect(); err != nil {
			return fmt.Errorf("gagal menyambungkan: %w", err)
		}
	}

	go syncAppState(ctx, b.Client)

	if b.SubBots != nil {
		b.SubBots.RestoreSaved(ctx)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println()
	util.Info("Shutdown", "Mematikan bot dan membersihkan proses...")
	if b.State != nil && b.State.warmer != nil {
		b.State.warmer.Cancel()
	}
	if b.SubBots != nil {
		b.SubBots.StopAll()
	}
	b.Pool.Stop()
	b.SentCache.Stop()
	b.Client.Disconnect()
	if b.stopNodeFilter != nil {
		b.stopNodeFilter()
	}
	util.WarnErr("Shutdown", "Gagal menutup database", b.Container.Close())
	util.Success("Shutdown", "Bot berhasil dimatikan dengan aman.")
	return nil
}

// syncAppState fetches WhatsApp app-state patches after connect/pairing.
// This is required to receive the NCT salt used for cstoken privacy tokens;
// without it, private-chat sends can be rejected by WhatsApp with error 463,
// especially right after a fresh pairing where no privacy tokens are stored.
func syncAppState(ctx context.Context, client *whatsmeow.Client) {
	for attempt := 0; attempt < 30; attempt++ {
		if client.Store.ID != nil && client.IsConnected() {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	if client.Store.ID == nil || !client.IsConnected() {
		util.Warn("AppState", "Sinkronisasi app state dilewati: WhatsApp belum terhubung")
		return
	}
	for _, name := range appstate.AllPatchNames {
		syncCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		err := client.FetchAppState(syncCtx, name, false, false)
		cancel()
		if err != nil {
			util.Warn("AppState", "Gagal sinkronisasi app state %s: %v", name, err)
		}
	}
	util.Success("AppState", "Sinkronisasi app state selesai")
}

func (b *Bot) handlePairing(ctx context.Context) error {
	qrChan, _ := b.Client.GetQRChannel(ctx)
	if err := b.Client.Connect(); err != nil {
		return fmt.Errorf("gagal menghubungkan ke server WhatsApp: %w", err)
	}

	for evt := range qrChan {
		if evt.Event == "code" {
			break
		}
	}

	phoneNumber := strings.TrimSpace(b.Config.PhoneNumber)
	if phoneNumber == "" {
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			return fmt.Errorf("nomor telepon belum diatur. Jalankan dengan opsi -phone <nomor> saat pertama kali")
		}

		fmt.Println()
		fmt.Println("┌──────────────────────────────────────────────────────────┐")
		fmt.Println("│           PENDAFTARAN NOMOR WHATSAPP (PAIRING)          │")
		fmt.Println("└──────────────────────────────────────────────────────────┘")
		fmt.Print("👉 Masukkan nomor HP WhatsApp Anda (contoh: 628123456789): ")
		reader := bufio.NewReader(os.Stdin)
		input, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("gagal membaca input nomor: %w", err)
		}
		phoneNumber = strings.TrimSpace(input)
	}

	phoneNumber = CleanPhoneNumber(phoneNumber)
	if phoneNumber == "" {
		return fmt.Errorf("nomor telepon tidak valid")
	}

	util.Info("Auth", "Meminta kode pairing untuk nomor: %s ...", phoneNumber)
	code, err := b.Client.PairPhone(ctx, phoneNumber, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return fmt.Errorf("gagal meminta pairing code: %w", err)
	}

	formattedCode := FormatPairingCode(code)

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════╗")
	fmt.Println("║               KODE PAIRING WHATSAPP ANDA                 ║")
	fmt.Printf("║                     >>  %s  <<                     ║\n", formattedCode)
	fmt.Println("╠══════════════════════════════════════════════════════════╣")
	fmt.Println("║ Langkah menghubungkan:                                   ║")
	fmt.Println("║ 1. Buka aplikasi WhatsApp di HP Anda                     ║")
	fmt.Println("║ 2. Buka menu Perangkat Tertaut (Linked Devices)          ║")
	fmt.Println("║ 3. Tekan 'Tautkan Perangkat'                             ║")
	fmt.Println("║ 4. Pilih 'Tautkan dengan nomor telepon saja'             ║")
	fmt.Println("║ 5. Masukkan 8 digit kode pairing di atas                 ║")
	fmt.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	return nil
}

func CleanPhoneNumber(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	if strings.HasPrefix(s, "08") {
		s = "628" + strings.TrimPrefix(s, "08")
	}
	return s
}

func FormatPairingCode(code string) string {
	cleaned := strings.ReplaceAll(code, "-", "")
	if len(cleaned) == 8 {
		return cleaned[:4] + "-" + cleaned[4:]
	}
	return code
}
