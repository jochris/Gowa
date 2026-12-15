package owner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
	"gowa/internal/command"
	"gowa/internal/util"
	"image"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxSWMediaBytes = 100 * 1024 * 1024

type videoProbeInfo struct {
	width      uint32
	height     uint32
	seconds    uint32
	videoCodec string
	audioCodec string
	formatName string
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
}

func init() {
	command.Register(&command.Command{
		Name:    "sw",
		Cmd:     "sw",
		Categ:   "owner",
		Desc:    "Upload Status WhatsApp HD (anti-burik) dari foto, video, dokumen foto/video, audio, atau teks",
		Alias:   []string{"upsw", "story", "status"},
		Execute: handleSW,
	})
}

func handleSW(ctx *command.Context) error {
	if !ctx.IsOwner {
		return ctx.Reply("❌ Perintah ini hanya dapat digunakan oleh pemilik bot.")
	}

	ctx.Typing()

	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	var targetMsg *waProto.Message
	if ctx.Event != nil && ctx.Event.Message != nil {
		unwrapped := command.UnwrapMessage(ctx.Event.Message)
		if detectSWMediaKind(unwrapped) != "" {
			targetMsg = unwrapped
		}
	}
	if targetMsg == nil {
		quoted := ctx.GetQuotedMessage()
		if quoted != nil && detectSWMediaKind(quoted) != "" {
			targetMsg = quoted
		}
	}

	caption := strings.TrimSpace(ctx.RawArgs)

	if targetMsg == nil {
		if caption == "" {
			return ctx.Reply(fmt.Sprintf(
				"*Cara Penggunaan %ssw (Status HD / Anti-Burik):*\n"+
					"- Balas *foto / video / dokumen (foto atau video HD)* dengan: `%ssw [caption opsional]`\n"+
					"- Kirim foto / video / dokumen langsung dengan caption: `%ssw [caption opsional]`\n"+
					"- Balas audio / VN dengan: `%ssw`\n"+
					"- Status teks: `%ssw <teks status>`\n\n"+
					"_Tips Anti-Burik: kirim foto/video sebagai *Dokumen* dulu ke chat, lalu reply dengan `%ssw` agar di-upload dalam kualitas asli tanpa kompresi WhatsApp._",
				ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix, ctx.BotPrefix,
			))
		}
		return uploadTextSW(baseCtx, ctx, caption)
	}

	_ = ctx.React("⏳")

	mediaKind := detectSWMediaKind(targetMsg)
	rawData, err := ctx.DownloadMedia(targetMsg)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengunduh media dari WhatsApp: " + err.Error())
	}
	if len(rawData) == 0 {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Data media kosong.")
	}
	if int64(len(rawData)) > maxSWMediaBytes {
		_ = ctx.React("❌")
		return ctx.Reply(fmt.Sprintf("❌ Ukuran file (%s) melebihi batas maksimal 100 MB.", util.FormatBytes(int64(len(rawData)))))
	}

	if caption == "" {
		caption = extractQuotedCaption(targetMsg)
	}

	recipientCount, privacyLabel := ensureStatusRecipients(baseCtx, ctx.Client)

	switch mediaKind {
	case "image":
		return uploadImageSW(baseCtx, ctx, rawData, detectSWMime(targetMsg, rawData), caption, recipientCount, privacyLabel)
	case "video":
		return uploadVideoSW(baseCtx, ctx, rawData, detectSWFileName(targetMsg), caption, recipientCount, privacyLabel)
	case "audio":
		return uploadAudioSW(baseCtx, ctx, rawData, recipientCount, privacyLabel)
	default:
		_ = ctx.React("❌")
		return ctx.Reply("❌ Format media tidak didukung untuk Status WhatsApp.")
	}
}

func detectSWMediaKind(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if msg.GetImageMessage() != nil {
		return "image"
	}
	if msg.GetVideoMessage() != nil {
		return "video"
	}
	if msg.GetAudioMessage() != nil {
		return "audio"
	}
	if doc := msg.GetDocumentMessage(); doc != nil {
		return ClassifyDocMedia(doc.GetMimetype(), doc.GetFileName())
	}
	return ""
}

func ClassifyDocMedia(mimeType, fileName string) string {
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	if idx := strings.Index(mt, ";"); idx != -1 {
		mt = strings.TrimSpace(mt[:idx])
	}
	if strings.HasPrefix(mt, "image/") {
		return "image"
	}
	if strings.HasPrefix(mt, "video/") {
		return "video"
	}
	if strings.HasPrefix(mt, "audio/") {
		return "audio"
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".heic", ".heif":
		return "image"
	case ".mp4", ".mov", ".mkv", ".webm", ".avi", ".m4v", ".3gp":
		return "video"
	case ".mp3", ".ogg", ".opus", ".m4a", ".wav", ".aac", ".flac":
		return "audio"
	default:
		return ""
	}
}

func detectSWMime(msg *waProto.Message, data []byte) string {
	mt := ""
	if img := msg.GetImageMessage(); img != nil {
		mt = img.GetMimetype()
	} else if doc := msg.GetDocumentMessage(); doc != nil {
		mt = doc.GetMimetype()
	}
	if idx := strings.Index(mt, ";"); idx != -1 {
		mt = strings.TrimSpace(mt[:idx])
	}
	if mt == "" || mt == "application/octet-stream" {
		mt = http.DetectContentType(data)
	}
	return strings.ToLower(strings.TrimSpace(mt))
}

func detectSWFileName(msg *waProto.Message) string {
	if doc := msg.GetDocumentMessage(); doc != nil {
		return doc.GetFileName()
	}
	return ""
}

func extractQuotedCaption(msg *waProto.Message) string {
	if msg == nil {
		return ""
	}
	if img := msg.GetImageMessage(); img != nil && !strings.HasPrefix(strings.TrimSpace(img.GetCaption()), ".") {
		return strings.TrimSpace(img.GetCaption())
	}
	if vid := msg.GetVideoMessage(); vid != nil && !strings.HasPrefix(strings.TrimSpace(vid.GetCaption()), ".") {
		return strings.TrimSpace(vid.GetCaption())
	}
	if doc := msg.GetDocumentMessage(); doc != nil && !strings.HasPrefix(strings.TrimSpace(doc.GetCaption()), ".") {
		return strings.TrimSpace(doc.GetCaption())
	}
	return ""
}

func ensureStatusRecipients(baseCtx context.Context, client *whatsmeow.Client) (int, string) {
	if client == nil {
		return 0, "Default"
	}
	pCtx, pCancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer pCancel()

	privacyList, err := client.GetStatusPrivacy(pCtx)
	privacyLabel := "Semua Kontak"
	isWhitelist := false
	whitelistCount := 0

	if err == nil && len(privacyList) > 0 {
		p := privacyList[0]
		switch p.Type {
		case types.StatusPrivacyTypeWhitelist:
			isWhitelist = true
			whitelistCount = len(p.List)
			privacyLabel = "Hanya Kontak Terpilih"
		case types.StatusPrivacyTypeBlacklist:
			privacyLabel = "Kontak Kecuali Daftar Hitam"
		default:
			privacyLabel = "Semua Kontak"
		}
	}

	if isWhitelist {
		return whitelistCount, privacyLabel
	}

	countNamedContacts := func() int {
		if client.Store == nil || client.Store.Contacts == nil {
			return 0
		}
		cCtx, cCancel := context.WithTimeout(baseCtx, 10*time.Second)
		defer cCancel()
		all, err := client.Store.Contacts.GetAllContacts(cCtx)
		if err != nil {
			return 0
		}
		n := 0
		for _, c := range all {
			if len(c.FullName) > 0 {
				n++
			}
		}
		return n
	}

	count := countNamedContacts()
	if count == 0 {
		syncCtx, syncCancel := context.WithTimeout(baseCtx, 20*time.Second)
		util.WarnErr("SW", "Gagal sinkronisasi kontak untuk status", client.FetchAppState(syncCtx, appstate.WAPatchCriticalUnblockLow, false, false))
		syncCancel()
		count = countNamedContacts()
	}

	return count, privacyLabel
}

func uploadTextSW(baseCtx context.Context, ctx *command.Context, text string) error {
	_ = ctx.React("⏳")
	recipientCount, privacyLabel := ensureStatusRecipients(baseCtx, ctx.Client)

	font := waProto.ExtendedTextMessage_SYSTEM_BOLD
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text:           proto.String(text),
			TextArgb:       proto.Uint32(0xFFFFFFFF),
			BackgroundArgb: proto.Uint32(0xFF1F2C34),
			Font:           &font,
		},
	}

	sendCtx, cancel := context.WithTimeout(baseCtx, 60*time.Second)
	defer cancel()

	resp, err := ctx.Client.SendMessage(sendCtx, types.StatusBroadcastJID, msg)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengunggah Status teks: " + err.Error())
	}
	if ctx.SentCache != nil && resp.ID != "" {
		ctx.SentCache.Add(string(resp.ID))
	}

	_ = ctx.React("✅")
	return ctx.Reply(fmt.Sprintf(
		"✅ *Status WhatsApp Berhasil Diunggah!*\n\n"+
			"- *Tipe:* Teks\n"+
			"- *Privasi:* %s (%d kontak)\n"+
			"- *ID:* `%s`",
		privacyLabel, recipientCount, resp.ID,
	))
}

func uploadImageSW(baseCtx context.Context, ctx *command.Context, rawData []byte, mimeType, caption string, recipientCount int, privacyLabel string) error {
	finalData := rawData
	finalMime := mimeType
	qualityMode := "Original HD (Tanpa Kompresi Ulang)"

	if finalMime != "image/jpeg" && finalMime != "image/png" {
		converted, err := convertImageToHighQualityJPEG(baseCtx, rawData)
		if err != nil {
			_ = ctx.React("❌")
			return ctx.Reply("❌ Gagal memproses format gambar: " + err.Error())
		}
		finalData = converted
		finalMime = "image/jpeg"
		qualityMode = "Konversi JPEG Kualitas Maksimal"
	}

	var width, height uint32
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(finalData)); err == nil {
		width = uint32(cfg.Width)
		height = uint32(cfg.Height)
	}

	thumb := generateImageThumb(baseCtx, finalData)

	upCtx, upCancel := context.WithTimeout(baseCtx, 90*time.Second)
	defer upCancel()

	upResp, err := ctx.Client.Upload(upCtx, finalData, whatsmeow.MediaImage)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengunggah gambar ke server WhatsApp: " + err.Error())
	}

	imgMsg := &waProto.ImageMessage{
		Caption:       proto.String(caption),
		Mimetype:      proto.String(finalMime),
		URL:           &upResp.URL,
		DirectPath:    &upResp.DirectPath,
		MediaKey:      upResp.MediaKey,
		FileEncSHA256: upResp.FileEncSHA256,
		FileSHA256:    upResp.FileSHA256,
		FileLength:    &upResp.FileLength,
	}
	if width > 0 && height > 0 {
		imgMsg.Width = proto.Uint32(width)
		imgMsg.Height = proto.Uint32(height)
	}
	if len(thumb) > 0 {
		imgMsg.JPEGThumbnail = thumb
	}

	sendCtx, sendCancel := context.WithTimeout(baseCtx, 60*time.Second)
	defer sendCancel()

	resp, err := ctx.Client.SendMessage(sendCtx, types.StatusBroadcastJID, &waProto.Message{
		ImageMessage: imgMsg,
	})
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengirim Status foto: " + err.Error())
	}
	if ctx.SentCache != nil && resp.ID != "" {
		ctx.SentCache.Add(string(resp.ID))
	}

	resInfo := "-"
	if width > 0 && height > 0 {
		resInfo = fmt.Sprintf("%dx%d", width, height)
	}

	_ = ctx.React("✅")
	return ctx.Reply(fmt.Sprintf(
		"✅ *Status Foto HD Berhasil Diunggah!*\n\n"+
			"- *Resolusi:* %s\n"+
			"- *Ukuran:* %s\n"+
			"- *Mode:* %s\n"+
			"- *Privasi:* %s (%d kontak)",
		resInfo, util.FormatBytes(int64(len(finalData))), qualityMode, privacyLabel, recipientCount,
	))
}

func uploadVideoSW(baseCtx context.Context, ctx *command.Context, rawData []byte, fileName, caption string, recipientCount int, privacyLabel string) error {
	finalData, info, thumb, qualityMode, err := prepareHDVideoForSW(baseCtx, rawData, fileName)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal memproses video: " + err.Error())
	}

	upCtx, upCancel := context.WithTimeout(baseCtx, 180*time.Second)
	defer upCancel()

	upResp, err := ctx.Client.Upload(upCtx, finalData, whatsmeow.MediaVideo)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengunggah video ke server WhatsApp: " + err.Error())
	}

	vidMsg := &waProto.VideoMessage{
		Caption:       proto.String(caption),
		Mimetype:      proto.String("video/mp4"),
		URL:           &upResp.URL,
		DirectPath:    &upResp.DirectPath,
		MediaKey:      upResp.MediaKey,
		FileEncSHA256: upResp.FileEncSHA256,
		FileSHA256:    upResp.FileSHA256,
		FileLength:    &upResp.FileLength,
	}
	if info.width > 0 && info.height > 0 {
		vidMsg.Width = proto.Uint32(info.width)
		vidMsg.Height = proto.Uint32(info.height)
	}
	if info.seconds > 0 {
		vidMsg.Seconds = proto.Uint32(info.seconds)
	}
	if len(thumb) > 0 {
		vidMsg.JPEGThumbnail = thumb
	}

	sendCtx, sendCancel := context.WithTimeout(baseCtx, 90*time.Second)
	defer sendCancel()

	resp, err := ctx.Client.SendMessage(sendCtx, types.StatusBroadcastJID, &waProto.Message{
		VideoMessage: vidMsg,
	})
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengirim Status video: " + err.Error())
	}
	if ctx.SentCache != nil && resp.ID != "" {
		ctx.SentCache.Add(string(resp.ID))
	}

	resInfo := "-"
	if info.width > 0 && info.height > 0 {
		resInfo = fmt.Sprintf("%dx%d", info.width, info.height)
	}
	durInfo := "-"
	if info.seconds > 0 {
		durInfo = fmt.Sprintf("%ds", info.seconds)
	}

	_ = ctx.React("✅")
	return ctx.Reply(fmt.Sprintf(
		"✅ *Status Video HD Berhasil Diunggah!*\n\n"+
			"- *Resolusi:* %s\n"+
			"- *Durasi:* %s\n"+
			"- *Ukuran:* %s\n"+
			"- *Mode:* %s\n"+
			"- *Privasi:* %s (%d kontak)",
		resInfo, durInfo, util.FormatBytes(int64(len(finalData))), qualityMode, privacyLabel, recipientCount,
	))
}

func uploadAudioSW(baseCtx context.Context, ctx *command.Context, rawData []byte, recipientCount int, privacyLabel string) error {
	convCtx, convCancel := context.WithTimeout(baseCtx, 60*time.Second)
	opusBytes, durSec, err := convertAudioToOpus(convCtx, rawData)
	convCancel()
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal memproses audio untuk Status: " + err.Error())
	}

	upCtx, upCancel := context.WithTimeout(baseCtx, 90*time.Second)
	defer upCancel()

	upResp, err := ctx.Client.Upload(upCtx, opusBytes, whatsmeow.MediaAudio)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengunggah audio ke server WhatsApp: " + err.Error())
	}

	audMsg := &waProto.AudioMessage{
		Mimetype:      proto.String("audio/ogg; codecs=opus"),
		PTT:           proto.Bool(true),
		URL:           &upResp.URL,
		DirectPath:    &upResp.DirectPath,
		MediaKey:      upResp.MediaKey,
		FileEncSHA256: upResp.FileEncSHA256,
		FileSHA256:    upResp.FileSHA256,
		FileLength:    &upResp.FileLength,
	}
	if durSec > 0 {
		audMsg.Seconds = proto.Uint32(durSec)
	}

	sendCtx, sendCancel := context.WithTimeout(baseCtx, 60*time.Second)
	defer sendCancel()

	resp, err := ctx.Client.SendMessage(sendCtx, types.StatusBroadcastJID, &waProto.Message{
		AudioMessage: audMsg,
	})
	if err != nil {
		_ = ctx.React("❌")
		return ctx.Reply("❌ Gagal mengirim Status audio: " + err.Error())
	}
	if ctx.SentCache != nil && resp.ID != "" {
		ctx.SentCache.Add(string(resp.ID))
	}

	_ = ctx.React("✅")
	return ctx.Reply(fmt.Sprintf(
		"✅ *Status Audio Berhasil Diunggah!*\n\n"+
			"- *Durasi:* %ds\n"+
			"- *Ukuran:* %s\n"+
			"- *Privasi:* %s (%d kontak)",
		durSec, util.FormatBytes(int64(len(opusBytes))), privacyLabel, recipientCount,
	))
}

func convertImageToHighQualityJPEG(baseCtx context.Context, inputData []byte) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "gowa_sw_img_*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input.img")
	outPath := filepath.Join(tmpDir, "output.jpg")
	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, err
	}

	procCtx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(procCtx, "ffmpeg", "-i", inPath, "-q:v", "1", "-y", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(outPath)
}

func generateImageThumb(baseCtx context.Context, inputData []byte) []byte {
	tmpDir, err := os.MkdirTemp("", "gowa_sw_thumb_*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "in.img")
	outPath := filepath.Join(tmpDir, "thumb.jpg")
	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil
	}

	procCtx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(procCtx, "ffmpeg", "-i", inPath, "-vf", "scale=160:-2", "-q:v", "6", "-y", outPath)
	if err := cmd.Run(); err != nil {
		return nil
	}
	b, err := os.ReadFile(outPath)
	util.WarnErr("SW", "Gagal membaca thumbnail status", err)
	return b
}

func probeVideoFile(baseCtx context.Context, path string) videoProbeInfo {
	var info videoProbeInfo
	procCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(procCtx, "ffprobe", "-v", "error", "-print_format", "json", "-show_streams", "-show_format", path)
	out, err := cmd.Output()
	if err != nil {
		return info
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return info
	}

	info.formatName = strings.ToLower(parsed.Format.FormatName)
	if parsed.Format.Duration != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); err == nil && f > 0 {
			info.seconds = uint32(f)
		}
	}

	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if info.videoCodec == "" {
				info.videoCodec = strings.ToLower(s.CodecName)
				if s.Width > 0 {
					info.width = uint32(s.Width)
				}
				if s.Height > 0 {
					info.height = uint32(s.Height)
				}
			}
		case "audio":
			if info.audioCodec == "" {
				info.audioCodec = strings.ToLower(s.CodecName)
			}
		}
	}

	return info
}

func prepareHDVideoForSW(baseCtx context.Context, rawData []byte, fileName string) ([]byte, videoProbeInfo, []byte, string, error) {
	tmpDir, err := os.MkdirTemp("", "gowa_sw_vid_*")
	if err != nil {
		return nil, videoProbeInfo{}, nil, "", err
	}
	defer os.RemoveAll(tmpDir)

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	if ext == "" {
		ext = ".mp4"
	}
	inPath := filepath.Join(tmpDir, "input"+ext)
	if err := os.WriteFile(inPath, rawData, 0600); err != nil {
		return nil, videoProbeInfo{}, nil, "", err
	}

	info := probeVideoFile(baseCtx, inPath)
	thumb := generateVideoThumb(baseCtx, inPath)

	isH264 := info.videoCodec == "h264"
	audioCompat := info.audioCodec == "" || info.audioCodec == "aac"
	isMP4 := strings.Contains(info.formatName, "mp4")

	if isMP4 && isH264 && audioCompat {
		return rawData, info, thumb, "Original HD (Tanpa Re-Encode)", nil
	}

	outPath := filepath.Join(tmpDir, "output.mp4")

	if isH264 && audioCompat {
		remuxCtx, cancel := context.WithTimeout(baseCtx, 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(remuxCtx, "ffmpeg", "-i", inPath, "-c", "copy", "-movflags", "+faststart", "-y", outPath)
		if err := cmd.Run(); err == nil {
			if b, rErr := os.ReadFile(outPath); rErr == nil && len(b) > 0 {
				return b, probeVideoFile(baseCtx, outPath), thumb, "Lossless Remux MP4 (Kualitas Asli)", nil
			}
		}
	}

	encCtx, cancel := context.WithTimeout(baseCtx, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(encCtx, "ffmpeg", "-i", inPath, "-c:v", "libx264", "-crf", "18", "-preset", "fast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", "-y", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, info, thumb, "", fmt.Errorf("ffmpeg konversi video gagal: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, info, thumb, "", err
	}
	return outBytes, probeVideoFile(baseCtx, outPath), thumb, "High-Quality H.264 (CRF 18)", nil
}

func generateVideoThumb(baseCtx context.Context, videoPath string) []byte {
	tmpDir := filepath.Dir(videoPath)
	thumbPath := filepath.Join(tmpDir, "vthumb.jpg")

	procCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(procCtx, "ffmpeg", "-i", videoPath, "-ss", "00:00:00.5", "-vframes", "1", "-vf", "scale=200:-2", "-q:v", "5", "-y", thumbPath)
	if err := cmd.Run(); err != nil {
		cmd2 := exec.CommandContext(procCtx, "ffmpeg", "-i", videoPath, "-vframes", "1", "-vf", "scale=200:-2", "-q:v", "5", "-y", thumbPath)
		if err2 := cmd2.Run(); err2 != nil {
			return nil
		}
	}
	b, err := os.ReadFile(thumbPath)
	util.WarnErr("SW", "Gagal membaca thumbnail video status", err)
	return b
}

func convertAudioToOpus(ctx context.Context, inputData []byte) ([]byte, uint32, error) {
	tmpDir, err := os.MkdirTemp("", "gowa_sw_audio_*")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input.bin")
	outPath := filepath.Join(tmpDir, "output.opus")

	if err := os.WriteFile(inPath, inputData, 0644); err != nil {
		return nil, 0, err
	}

	cmd := exec.CommandContext(ctx, "ffmpeg", "-i", inPath, "-vn", "-c:a", "libopus", "-b:a", "128k", "-vbr", "on", "-f", "ogg", "-y", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, 0, fmt.Errorf("ffmpeg error: %v, output: %s", err, string(out))
	}

	var durSec uint32
	probeCmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", outPath)
	if pOut, err := probeCmd.Output(); err == nil {
		var f float64
		if _, scanErr := fmt.Sscanf(strings.TrimSpace(string(pOut)), "%f", &f); scanErr == nil && f > 0 {
			durSec = uint32(f)
		}
	}

	opusBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, 0, err
	}

	return opusBytes, durSec, nil
}
