package uiapp

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo/ui"
)

func buildTestHCAForUI(sampleRate, channels, frameCount, frameSize int) []byte {
	var hdr bytes.Buffer
	hdr.Write([]byte{'H', 'C', 'A', 0x00})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0x0200))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))

	hdr.Write([]byte{'f', 'm', 't', 0x00})
	hdr.WriteByte(byte(channels))
	hdr.WriteByte(byte((sampleRate >> 16) & 0xFF))
	hdr.WriteByte(byte((sampleRate >> 8) & 0xFF))
	hdr.WriteByte(byte(sampleRate & 0xFF))
	_ = binary.Write(&hdr, binary.BigEndian, uint32(frameCount))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(128))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(256))

	hdr.Write([]byte{'c', 'o', 'm', 'p'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(frameSize))
	hdr.Write([]byte{1, 15, 1, 0, 128, 64, 0, 0, 0, 0})

	hdr.Write([]byte{'c', 'i', 'p', 'h'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))

	hdrBytes := hdr.Bytes()
	binary.BigEndian.PutUint16(hdrBytes[6:8], uint16(len(hdrBytes)))
	binary.BigEndian.PutUint16(hdrBytes[len(hdrBytes)-2:], testHCACRC16(hdrBytes[:len(hdrBytes)-2]))

	out := make([]byte, len(hdrBytes)+frameCount*frameSize)
	copy(out, hdrBytes)
	for f := 0; f < frameCount; f++ {
		frame := out[len(hdrBytes)+f*frameSize : len(hdrBytes)+(f+1)*frameSize]
		frame[0] = 0xFF
		frame[1] = 0xFF
		binary.BigEndian.PutUint16(frame[frameSize-2:], testHCACRC16(frame[:frameSize-2]))
	}
	return out
}

func testHCACRC16(data []byte) uint16 {
	var sum uint16
	for _, b := range data {
		sum ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if sum&0x8000 != 0 {
				sum = (sum << 1) ^ 0x8005
			} else {
				sum <<= 1
			}
		}
	}
	return sum
}

func TestHCAMusicPlaybackStreamAndExportUI(t *testing.T) {
	hcaRaw := buildTestHCAForUI(44100, 2, 4, 0x100)

	// 1. 验证 mygo/audio 播放器可以直接打开纯 Go HCAStream
	p, err := safeOpenHCAStream(hcaRaw)
	if err != nil || p == nil {
		t.Fatalf("safeOpenHCAStream 失败: p=%v err=%v", p, err)
	}
	if dur := p.Duration(); dur <= 0 {
		p.Close()
		t.Fatalf("HCA 播放器时长无效: %v", dur)
	}
	p.Close()

	// 2. 验证音乐工作台渲染 HCA 曲目时展示 .wav / .hca / .scd 导出按钮并正常导出
	app := newZHApp(t, t.TempDir())
	hcaEntry := gamedata.MusicEntry{
		Key:        "bgm:900",
		Kind:       gamedata.MusicKindBGM,
		ID:         900,
		Title:      "森之都测试曲",
		File:       "music/ffxiv/BGM_Town_Gri_Day.scd",
		FileStem:   "BGM_Town_Gri_Day",
		FileExists: true,
	}
	store := &gamedata.Store{
		HasCN:       true,
		CNVersion:   "2026.10.01",
		PrimaryLang: sqpack.LangChineseSimplified,
		Music:       []gamedata.MusicEntry{hcaEntry},
		BGMs:        []gamedata.MusicEntry{hcaEntry},
		MusicByKey:  map[string]gamedata.MusicEntry{hcaEntry.Key: hcaEntry},
		BGMByID:     map[int]gamedata.MusicEntry{hcaEntry.ID: hcaEntry},
	}
	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabMusic
	app.refreshMusicList()
	app.selectMusic(gamedata.MusicKindBGM, hcaEntry.ID)
	app.musicAudioSlot = musicAudioSlot{
		key: hcaEntry.Key,
		detail: &gamedata.MusicAudioDetail{
			File:        hcaEntry.File,
			FileSize:    len(hcaRaw) + 0x80,
			SCDVersion:  3,
			Format:      sqpack.ScdFormatHCA,
			FormatName:  sqpack.ScdFormatHCA.FormatName(),
			Playable:    true,
			Channels:    2,
			SampleRate:  44100,
			DurationSec: 0.08,
			HCAData:     hcaRaw,
			RawSCD:      []byte("SEDBSSCF-hca-raw"),
		},
	}

	tt := ui.NewTester(app.View, 1366, 768)
	app.SyncUI()
	tt.Frame()
	if !tt.HasText(app.t("music.export_wav")) {
		t.Fatalf("CRI HCA 曲目详情页缺少「导出 .wav」按钮: %v", tt.Texts())
	}
	if !tt.HasText(app.t("music.export_hca")) {
		t.Fatalf("CRI HCA 曲目详情页缺少「导出 .hca」按钮: %v", tt.Texts())
	}
	if !tt.HasText(app.t("music.export_scd")) {
		t.Fatalf("CRI HCA 曲目详情页缺少「导出 .scd」按钮: %v", tt.Texts())
	}

	// 验证 exportMusicEntryAudioMode 导出 WAV、HCA 与 SCD 均有效
	var gotPayload []byte
	app.musicExportHook = func(_ gamedata.MusicEntry, _ bool, data []byte) {
		gotPayload = data
	}

	app.exportMusicEntryAudioMode(hcaEntry, musicExportPlayable)
	if len(gotPayload) < 44 || string(gotPayload[0:4]) != "RIFF" || string(gotPayload[8:12]) != "WAVE" {
		t.Fatalf("HCA 可播放导出未生成有效 WAV: len=%d", len(gotPayload))
	}

	gotPayload = nil
	app.exportMusicEntryAudioMode(hcaEntry, musicExportHCA)
	if !bytes.Equal(gotPayload, hcaRaw) {
		t.Fatalf("HCA 原始流导出结果不匹配: len=%d (want %d)", len(gotPayload), len(hcaRaw))
	}

	gotPayload = nil
	app.exportMusicEntryAudioMode(hcaEntry, musicExportSCD)
	if string(gotPayload) != "SEDBSSCF-hca-raw" {
		t.Fatalf("SCD 容器导出结果不匹配: %q", string(gotPayload))
	}
}
