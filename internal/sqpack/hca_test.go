package sqpack

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildSyntheticHCA 构造一个合法的 CRI HCA v2.0 音频流（含静音/有效帧、可选循环点与合法 CRC16）。
func buildSyntheticHCA(sampleRate, channels, frameCount, frameSize int, withLoop bool) []byte {
	var hdr bytes.Buffer
	// HCA\0 + version(v2.00) + headerSize(placeholder)
	hdr.Write([]byte{'H', 'C', 'A', 0x00})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(hcaVersionV200))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0)) // 稍后回填

	// fmt\0: channels(1) + sampleRate(3) + frameCount(4) + encoderDelay(2) + encoderPadding(2)
	hdr.Write([]byte{'f', 'm', 't', 0x00})
	hdr.WriteByte(byte(channels))
	hdr.WriteByte(byte((sampleRate >> 16) & 0xFF))
	hdr.WriteByte(byte((sampleRate >> 8) & 0xFF))
	hdr.WriteByte(byte(sampleRate & 0xFF))
	_ = binary.Write(&hdr, binary.BigEndian, uint32(frameCount))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(128)) // encoderDelay
	_ = binary.Write(&hdr, binary.BigEndian, uint16(256)) // encoderPadding

	// comp: frameSize(2) + minRes(1) + maxRes(1) + trackCount(1) + chCfg(1) + totalBand(1) + baseBand(1) + stereoBand(1) + bandsPerHFR(1) + msStereo(1) + reserved(1)
	hdr.Write([]byte{'c', 'o', 'm', 'p'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(frameSize))
	hdr.WriteByte(1)   // minResolution
	hdr.WriteByte(15)  // maxResolution
	hdr.WriteByte(1)   // trackCount
	hdr.WriteByte(0)   // channelConfig
	hdr.WriteByte(128) // totalBandCount
	hdr.WriteByte(64)  // baseBandCount
	hdr.WriteByte(0)   // stereoBandCount
	hdr.WriteByte(0)   // bandsPerHFRGroup
	hdr.WriteByte(0)   // msStereo
	hdr.WriteByte(0)   // reserved

	if withLoop && frameCount >= 3 {
		hdr.Write([]byte{'l', 'o', 'o', 'p'})
		_ = binary.Write(&hdr, binary.BigEndian, uint32(1))            // loopStartFrame
		_ = binary.Write(&hdr, binary.BigEndian, uint32(frameCount-1)) // loopEndFrame
		_ = binary.Write(&hdr, binary.BigEndian, uint16(64))           // loopStartDelay
		_ = binary.Write(&hdr, binary.BigEndian, uint16(128))          // loopEndPadding
	}

	// ciph: type 0 (unencrypted)
	hdr.Write([]byte{'c', 'i', 'p', 'h'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))

	// 末尾预留 2 字节 CRC16
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))
	hdrBytes := hdr.Bytes()
	binary.BigEndian.PutUint16(hdrBytes[6:8], uint16(len(hdrBytes)))
	hdrCRC := hcaCRC16(hdrBytes[:len(hdrBytes)-2])
	binary.BigEndian.PutUint16(hdrBytes[len(hdrBytes)-2:], hdrCRC)

	// 构造 frameCount 个合法帧（sync=0xFFFF + 合法全零帧内容 + 正确 CRC16）
	out := make([]byte, len(hdrBytes)+frameCount*frameSize)
	copy(out, hdrBytes)
	for f := 0; f < frameCount; f++ {
		frame := out[len(hdrBytes)+f*frameSize : len(hdrBytes)+(f+1)*frameSize]
		frame[0] = 0xFF
		frame[1] = 0xFF
		crc := hcaCRC16(frame[:frameSize-2])
		binary.BigEndian.PutUint16(frame[frameSize-2:], crc)
	}
	return out
}

func buildSyntheticHCASCD(hcaPayload []byte, headerSize int) []byte {
	const (
		tablesOff   = 0x30
		audioTblOff = 0x60
		entryOff    = 0x80
		extraHdrLen = 0x18
	)
	streamData := hcaPayload[headerSize:]
	streamSize := uint32(len(streamData))
	subInfoSize := uint32(extraHdrLen + headerSize)
	totalSize := entryOff + 0x20 + int(subInfoSize) + len(streamData)

	buf := make([]byte, totalSize)
	copy(buf[0:8], "SEDBSSCF")
	binary.LittleEndian.PutUint32(buf[0x08:0x0c], 3)
	buf[0x0c] = 0x00
	buf[0x0d] = 0x04
	binary.LittleEndian.PutUint16(buf[0x0e:0x10], tablesOff)
	binary.LittleEndian.PutUint32(buf[0x10:0x14], uint32(totalSize))

	binary.LittleEndian.PutUint16(buf[tablesOff+0x04:tablesOff+0x06], 1)
	binary.LittleEndian.PutUint32(buf[tablesOff+0x0c:tablesOff+0x10], audioTblOff)
	binary.LittleEndian.PutUint32(buf[audioTblOff:audioTblOff+4], entryOff)

	binary.LittleEndian.PutUint32(buf[entryOff+0x00:entryOff+0x04], streamSize)
	binary.LittleEndian.PutUint32(buf[entryOff+0x04:entryOff+0x08], 2)
	binary.LittleEndian.PutUint32(buf[entryOff+0x08:entryOff+0x0c], 48000)
	binary.LittleEndian.PutUint32(buf[entryOff+0x0c:entryOff+0x10], uint32(ScdFormatHCA))
	binary.LittleEndian.PutUint32(buf[entryOff+0x18:entryOff+0x1c], subInfoSize)

	subInfoPos := entryOff + 0x20
	buf[subInfoPos+0x00] = 2 // version
	buf[subInfoPos+0x01] = extraHdrLen
	binary.LittleEndian.PutUint16(buf[subInfoPos+0x02:subInfoPos+0x04], uint16(headerSize))
	copy(buf[subInfoPos+extraHdrLen:], hcaPayload[:headerSize])

	// 使用与 FF14 SCD 0x1A 相同的 XOR 加密帧数据段
	encStream := make([]byte, len(streamData))
	copy(encStream, streamData)
	keyXor := byte(streamSize & 0x7F)
	keyStart := byte((streamSize & 0x3F) + uint32(headerSize))
	for i := range encStream {
		encStream[i] ^= oggXorTable[(int(keyStart)+i)&0xFF] ^ keyXor
	}
	copy(buf[subInfoPos+int(subInfoSize):], encStream)
	return buf
}

func TestParseSCDHCASyntheticStreamAndWAV(t *testing.T) {
	hcaRaw := buildSyntheticHCA(48000, 2, 4, 0x100, true)
	hdrSize := int(binary.BigEndian.Uint16(hcaRaw[6:8]))
	scd := buildSyntheticHCASCD(hcaRaw, hdrSize)

	info, err := ParseSCD(scd)
	if err != nil {
		t.Fatalf("ParseSCD HCA 失败: %v", err)
	}
	if info.Format != ScdFormatHCA || !bytes.Equal(info.HCAData, hcaRaw) {
		t.Fatalf("HCA 解密重组结果不匹配: format=%v hcaMatch=%v", info.Format, bytes.Equal(info.HCAData, hcaRaw))
	}
	wantSamples := int64(4*hcaSamplesPerFrame - 128 - 256)
	if info.SampleRate != 48000 || info.Channels != 2 || info.TotalSamples != wantSamples {
		t.Fatalf("HCA 元信息不符: sr=%d ch=%d total=%d (want %d)", info.SampleRate, info.Channels, info.TotalSamples, wantSamples)
	}
	if !info.HasLoop || info.LoopStartSample != 1*1024-128+64 || info.LoopEndSample != 3*1024-128+(1024-128) {
		t.Fatalf("HCA 循环点不符: has=%v start=%d end=%d", info.HasLoop, info.LoopStartSample, info.LoopEndSample)
	}

	// 验证流式解码与精准 Seek
	stream, err := NewHCAStream(info.HCAData)
	if err != nil {
		t.Fatalf("NewHCAStream 失败: %v", err)
	}
	if stream.Len() != wantSamples || stream.Channels() != 2 || stream.SampleRate() != 48000 {
		t.Fatalf("HCAStream 参数异常: len=%d ch=%d sr=%d", stream.Len(), stream.Channels(), stream.SampleRate())
	}
	var totalFrames int64
	buf := make([]float32, 512*2)
	for {
		n, rErr := stream.Read(buf)
		totalFrames += int64(n / 2)
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			t.Fatalf("HCAStream.Read 失败: %v", rErr)
		}
	}
	if totalFrames != wantSamples {
		t.Fatalf("流式读取总帧数不符: got=%d want=%d", totalFrames, wantSamples)
	}

	// Seek 到中间位置再读到末尾
	if err := stream.SetPosition(1500); err != nil {
		t.Fatalf("SetPosition 失败: %v", err)
	}
	var tailFrames int64
	for {
		n, rErr := stream.Read(buf)
		tailFrames += int64(n / 2)
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			t.Fatalf("Seek 后 Read 失败: %v", rErr)
		}
	}
	if tailFrames != wantSamples-1500 {
		t.Fatalf("Seek 后剩余帧数不符: got=%d want=%d", tailFrames, wantSamples-1500)
	}

	// 验证 WAV 导出结构与数据长度
	wav, err := DecodeHCAToWAV(info.HCAData)
	if err != nil {
		t.Fatalf("DecodeHCAToWAV 失败: %v", err)
	}
	wantWAVSize := 44 + int(wantSamples)*2*2
	if len(wav) != wantWAVSize || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatalf("WAV 输出格式异常: len=%d (want %d)", len(wav), wantWAVSize)
	}
}

func TestParseRealClientHCABGM(t *testing.T) {
	envRaw, err := os.ReadFile(filepath.Join("..", "..", ".env"))
	if err != nil {
		t.Skip("本地未配置 .env，跳过真实客户端 HCA 测试")
	}
	var roots []string
	for _, line := range strings.Split(string(envRaw), "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"FFXIV_GLOBAL_PATH=", "FFXIV_CN_PATH="} {
			if strings.HasPrefix(line, prefix) {
				p := strings.Trim(strings.TrimPrefix(line, prefix), `"`)
				if p != "" {
					roots = append(roots, p)
				}
			}
		}
	}
	if len(roots) == 0 {
		t.Skip("本地 .env 未配置客户端路径，跳过真实客户端 HCA 测试")
	}

	targets := []string{
		"music/ffxiv/BGM_Town_Gri_Day.scd",
		"music/ffxiv/BGM_Town_Gri_Night.scd",
	}
	verified := 0
	for _, root := range roots {
		gamePath := filepath.Join(root, "game")
		if _, err := os.Stat(gamePath); err != nil {
			continue
		}
		r := NewGameReader(gamePath)
		for _, file := range targets {
			raw, err := r.ReadFile(file)
			if err != nil || len(raw) < 0x60 {
				continue
			}
			info, err := ParseSCD(raw)
			if err != nil {
				r.Close()
				t.Fatalf("解析真实 HCA 文件 %s 失败: %v", file, err)
			}
			if info.Format != ScdFormatHCA {
				// 旧版本客户端可能仍为 Ogg Vorbis，跳过非 HCA 文件
				continue
			}
			if len(info.HCAData) == 0 || info.SampleRate <= 0 || info.Channels <= 0 || info.TotalSamples <= 0 {
				r.Close()
				t.Fatalf("真实 HCA 文件 %s 解析结果异常: %+v", file, info)
			}
			stream, err := NewHCAStream(info.HCAData)
			if err != nil {
				r.Close()
				t.Fatalf("真实 HCA %s 创建流失败: %v", file, err)
			}
			buf := make([]float32, 2048*stream.Channels())
			var gotFrames int64
			var maxAbs float64
			for {
				n, rErr := stream.Read(buf)
				gotFrames += int64(n / stream.Channels())
				for i := 0; i < n; i++ {
					v := float64(buf[i])
					if math.IsNaN(v) || math.IsInf(v, 0) {
						r.Close()
						t.Fatalf("真实 HCA %s 解码产生非法浮点值: %v", file, v)
					}
					if av := math.Abs(v); av > maxAbs {
						maxAbs = av
					}
				}
				if rErr == io.EOF {
					break
				}
				if rErr != nil {
					r.Close()
					t.Fatalf("真实 HCA %s 解码失败: %v", file, rErr)
				}
			}
			if gotFrames != stream.Len() || maxAbs < 0.01 {
				r.Close()
				t.Fatalf("真实 HCA %s 解码统计异常: frames=%d/%d maxAbs=%.4f", file, gotFrames, stream.Len(), maxAbs)
			}
			seekPos := stream.Len() / 2
			if info.HasLoop {
				seekPos = info.LoopStartSample
			}
			if err := stream.SetPosition(seekPos); err != nil {
				r.Close()
				t.Fatalf("真实 HCA %s SetPosition 失败: %v", file, err)
			}
			if n, rErr := stream.Read(buf); rErr != nil || n == 0 {
				r.Close()
				t.Fatalf("真实 HCA %s Seek 后读取失败: n=%d err=%v", file, n, rErr)
			}
			if verified == 0 {
				wav, wErr := DecodeHCAToWAV(info.HCAData)
				if wErr != nil || len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
					r.Close()
					t.Fatalf("真实 HCA %s 导出 WAV 失败: len=%d err=%v", file, len(wav), wErr)
				}
			}
			verified++
			t.Logf("真实 HCA 验证通过: %s (%dHz, %dch, %.1fs, loop=%v[%d~%d], peak=%.3f)",
				file, info.SampleRate, info.Channels, info.Duration.Seconds(), info.HasLoop, info.LoopStartSample, info.LoopEndSample, maxAbs)
		}
		r.Close()
		if verified > 0 {
			break
		}
	}
	if verified == 0 {
		t.Skip("当前本地客户端未包含示例 CRI HCA 曲目，跳过真实 HCA 验证")
	}
}
