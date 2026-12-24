package sqpack

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// 本文件实现纯 Go 零外部依赖的 CRI HCA (High Compression Audio) 解码器、
// 流式音频读取器 (兼容 mygo/audio.Decoder) 及 WAV (16-bit PCM) 编码器。
// 核心解码逻辑移植自开源项目 vgmstream (clHCA / ISC License)。

const (
	hcaVersionV101 = 0x0101
	hcaVersionV102 = 0x0102
	hcaVersionV103 = 0x0103
	hcaVersionV200 = 0x0200
	hcaVersionV300 = 0x0300

	hcaMinFrameSize = 0x08
	hcaMaxFrameSize = 0xFFFF

	hcaChunkMask          = 0x7F7F7F7F
	hcaSubframes          = 8
	hcaSamplesPerSubframe = 128
	hcaSamplesPerFrame    = hcaSubframes * hcaSamplesPerSubframe // 1024
	hcaMDCTBits           = 7

	hcaMinChannels = 1
	hcaMaxChannels = 16

	hcaChannelConfigAmbisonics = 0x80
	hcaMinSampleRate           = 1
	hcaMaxSampleRate           = 0x7FFFFF
	hcaDefaultRandom           = 1
)

type hcaChannelType uint8

const (
	hcaChDiscrete hcaChannelType = iota
	hcaChStereoPrimary
	hcaChStereoSecondary
)

// HCAInfo 描述从 CRI HCA 头部提取的完整音频参数与循环点信息。
type HCAInfo struct {
	Version           uint16
	HeaderSize        int
	SampleRate        int
	Channels          int
	BlockSize         int
	BlockCount        int
	EncoderDelay      int
	EncoderPadding    int
	LoopEnabled       bool
	LoopStartBlock    int
	LoopEndBlock      int
	LoopStartDelay    int
	LoopEndPadding    int
	SamplesPerBlock   int
	Comment           string
	EncryptionEnabled bool

	// 派生播放参数（已扣除 EncoderDelay 与 EncoderPadding）
	SampleCount     int64
	LoopStartSample int64
	LoopEndSample   int64
	Ambisonics      bool
}

type hcaChannelState struct {
	chType        hcaChannelType
	codedCount    int
	intensity     [hcaSubframes]uint8
	scalefactors  [hcaSamplesPerSubframe]uint8
	resolution    [hcaSamplesPerSubframe]uint8
	noises        [hcaSamplesPerSubframe]uint8
	noiseCount    int
	validCount    int
	gain          [hcaSamplesPerSubframe]float32
	spectra       [hcaSubframes][hcaSamplesPerSubframe]float32
	temp          [hcaSamplesPerSubframe]float32
	imdctPrevious [hcaSamplesPerSubframe]float32
	wave          [hcaSubframes][hcaSamplesPerSubframe]float32
}

// HCADecoder 为纯 Go 的 CRI HCA 帧级解码器。
type HCADecoder struct {
	valid            bool
	version          uint16
	headerSize       int
	channels         int
	sampleRate       int
	frameCount       int
	encoderDelay     int
	encoderPadding   int
	frameSize        int
	minResolution    uint8
	maxResolution    uint8
	trackCount       int
	channelConfig    uint8
	stereoType       uint8
	totalBandCount   int
	baseBandCount    int
	stereoBandCount  int
	bandsPerHFRGroup int
	msStereo         uint8
	vbrMaxFrameSize  int
	vbrNoiseLevel    int
	athType          int
	loopStartFrame   int
	loopEndFrame     int
	loopStartDelay   int
	loopEndPadding   int
	loopFlag         bool
	ciphType         int
	keycode          uint64
	rvaVolume        float32
	comment          string

	hfrGroupCount int
	athCurve      [hcaSamplesPerSubframe]uint8
	cipherTable   [256]uint8
	random        uint32
	ch            [hcaMaxChannels]hcaChannelState
	blockBuf      []byte
}

type hcaBitReader struct {
	data    []byte
	bitSize int
	bitPos  int
}

func (br *hcaBitReader) init(data []byte) {
	br.data = data
	br.bitSize = len(data) * 8
	br.bitPos = 0
}

func (br *hcaBitReader) remainingBytes() int {
	remBits := br.bitSize - br.bitPos
	if remBits <= 0 {
		return 0
	}
	return remBits >> 3
}

func (br *hcaBitReader) peek(bitsRead int) uint32 {
	if bitsRead <= 0 || br.bitPos < 0 || br.bitPos > br.bitSize || bitsRead > br.bitSize-br.bitPos {
		return 0
	}
	bitRem := br.bitPos & 7
	bitOffset := bitsRead + bitRem
	byteIdx := br.bitPos >> 3

	var v uint32
	switch {
	case bitOffset >= 25:
		mask := uint32(0xFFFFFFFF) >> uint(bitRem)
		v = uint32(br.data[byteIdx])<<24 |
			uint32(br.data[byteIdx+1])<<16 |
			uint32(br.data[byteIdx+2])<<8 |
			uint32(br.data[byteIdx+3])
		v &= mask
		v >>= uint(32 - bitRem - bitsRead)
	case bitOffset >= 17:
		mask := uint32(0xFFFFFF) >> uint(bitRem)
		v = uint32(br.data[byteIdx])<<16 |
			uint32(br.data[byteIdx+1])<<8 |
			uint32(br.data[byteIdx+2])
		v &= mask
		v >>= uint(24 - bitRem - bitsRead)
	case bitOffset >= 9:
		mask := uint32(0xFFFF) >> uint(bitRem)
		v = uint32(br.data[byteIdx])<<8 |
			uint32(br.data[byteIdx+1])
		v &= mask
		v >>= uint(16 - bitRem - bitsRead)
	default:
		mask := uint32(0xFF) >> uint(bitRem)
		v = uint32(br.data[byteIdx])
		v &= mask
		v >>= uint(8 - bitRem - bitsRead)
	}
	return v
}

func (br *hcaBitReader) read(bits int) uint32 {
	v := br.peek(bits)
	br.bitPos += bits
	return v
}

func (br *hcaBitReader) skip(bits int) {
	br.bitPos += bits
}

func hcaCRC16(data []byte) uint16 {
	var sum uint16
	for _, b := range data {
		sum = (sum << 8) ^ hcaCRCTable[(sum>>8)^uint16(b)]
	}
	return sum
}

// ParseHCAHeader 快速校验并解析 CRI HCA 数据头部信息。
func ParseHCAHeader(data []byte) (*HCAInfo, error) {
	dec := &HCADecoder{}
	if err := dec.DecodeHeader(data); err != nil {
		return nil, err
	}
	info := dec.Info()
	// 若流体积小于标称的 blockCount*blockSize，则按实际可用帧数修正样本数
	if info.BlockSize > 0 && len(data) > info.HeaderSize {
		availBlocks := (len(data) - info.HeaderSize) / info.BlockSize
		if availBlocks < info.BlockCount {
			info.BlockCount = availBlocks
			samples := int64(availBlocks)*int64(info.SamplesPerBlock) - int64(info.EncoderDelay) - int64(info.EncoderPadding)
			if samples < 0 {
				samples = 0
			}
			info.SampleCount = samples
		}
	}
	return &info, nil
}

// DecodeHeader 解析并验证 HCA 头部（要求传入数据至少包含完整 headerSize 字节）。
func (h *HCADecoder) DecodeHeader(data []byte) error {
	if h == nil || len(data) < 0x08 {
		return errors.New("HCA 头部长度不足")
	}
	*h = HCADecoder{keycode: h.keycode}

	var br hcaBitReader
	br.init(data)

	// 1. "HCA\0" 基础头
	if (br.peek(32) & hcaChunkMask) != 0x48434100 {
		return errors.New("无效的 HCA 魔数")
	}
	br.skip(32)
	h.version = uint16(br.read(16))
	h.headerSize = int(br.read(16))

	switch h.version {
	case hcaVersionV101, hcaVersionV102, hcaVersionV103, hcaVersionV200, hcaVersionV300:
	default:
		return fmt.Errorf("不支持的 HCA 版本: 0x%04X", h.version)
	}
	if h.headerSize < 0x18 || len(data) < h.headerSize {
		return fmt.Errorf("HCA 头部尺寸异常: headerSize=%d dataLen=%d", h.headerSize, len(data))
	}
	if hcaCRC16(data[:h.headerSize]) != 0 {
		return errors.New("HCA 头部 CRC16 校验失败")
	}
	// 限定头部读取边界为 headerSize（末尾 2 字节为 CRC）
	br.bitSize = h.headerSize * 8

	// 2. "fmt\0" 格式块
	if br.remainingBytes() < 0x10 || (br.peek(32)&hcaChunkMask) != 0x666D7400 {
		return errors.New("HCA 缺少 fmt 区块")
	}
	br.skip(32)
	h.channels = int(br.read(8))
	h.sampleRate = int(br.read(24))
	h.frameCount = int(br.read(32))
	h.encoderDelay = int(br.read(16))
	h.encoderPadding = int(br.read(16))

	if h.channels < hcaMinChannels || h.channels > hcaMaxChannels {
		return fmt.Errorf("不支持的 HCA 声道数: %d", h.channels)
	}
	if h.frameCount <= 0 {
		return errors.New("HCA 帧数为 0")
	}
	if h.sampleRate < hcaMinSampleRate || h.sampleRate > hcaMaxSampleRate {
		return fmt.Errorf("无效的 HCA 采样率: %d", h.sampleRate)
	}

	// 3. "comp" (v2+) 或 "dec\0" (v1.x) 压缩参数块
	if br.remainingBytes() >= 0x10 && (br.peek(32)&hcaChunkMask) == 0x636F6D70 {
		br.skip(32)
		h.frameSize = int(br.read(16))
		h.minResolution = uint8(br.read(8))
		h.maxResolution = uint8(br.read(8))
		h.trackCount = int(br.read(8))
		h.channelConfig = uint8(br.read(8))
		h.totalBandCount = int(br.read(8))
		h.baseBandCount = int(br.read(8))
		h.stereoBandCount = int(br.read(8))
		h.bandsPerHFRGroup = int(br.read(8))
		h.msStereo = uint8(br.read(8))
		br.skip(8) // reserved
	} else if br.remainingBytes() >= 0x0C && (br.peek(32)&hcaChunkMask) == 0x64656300 {
		br.skip(32)
		h.frameSize = int(br.read(16))
		h.minResolution = uint8(br.read(8))
		h.maxResolution = uint8(br.read(8))
		h.totalBandCount = int(br.read(8)) + 1
		h.baseBandCount = int(br.read(8)) + 1
		h.trackCount = int(br.read(4))
		h.channelConfig = uint8(br.read(4))
		h.stereoType = uint8(br.read(8))
		if h.stereoType == 0 {
			h.baseBandCount = h.totalBandCount
		}
		h.stereoBandCount = h.totalBandCount - h.baseBandCount
		h.bandsPerHFRGroup = 0
	} else {
		return errors.New("HCA 缺少 comp/dec 区块")
	}

	// 4. "vbr\0" 可选块
	if br.remainingBytes() >= 0x08 && (br.peek(32)&hcaChunkMask) == 0x76627200 {
		br.skip(32)
		h.vbrMaxFrameSize = int(br.read(16))
		h.vbrNoiseLevel = int(br.read(16))
		if !(h.frameSize == 0 && h.vbrMaxFrameSize > 8 && h.vbrMaxFrameSize <= 0x1FF) {
			return errors.New("HCA VBR 参数无效")
		}
	}

	// 5. "ath\0" 可选块
	if br.remainingBytes() >= 0x06 && (br.peek(32)&hcaChunkMask) == 0x61746800 {
		br.skip(32)
		h.athType = int(br.read(16))
	} else if h.version < hcaVersionV200 {
		h.athType = 1
	} else {
		h.athType = 0
	}

	// 6. "loop" 可选块
	if br.remainingBytes() >= 0x10 && (br.peek(32)&hcaChunkMask) == 0x6C6F6F70 {
		br.skip(32)
		h.loopStartFrame = int(br.read(32))
		h.loopEndFrame = int(br.read(32))
		h.loopStartDelay = int(br.read(16))
		h.loopEndPadding = int(br.read(16))
		h.loopFlag = true
		if h.loopStartFrame < 0 || h.loopStartFrame > h.loopEndFrame || h.loopEndFrame >= h.frameCount {
			return errors.New("HCA 循环帧范围越界")
		}
	}

	// 7. "ciph" 可选加密块
	if br.remainingBytes() >= 0x06 && (br.peek(32)&hcaChunkMask) == 0x63697068 {
		br.skip(32)
		h.ciphType = int(br.read(16))
		if h.ciphType != 0 && h.ciphType != 1 && h.ciphType != 56 {
			return fmt.Errorf("不支持的 HCA 加密类型: %d", h.ciphType)
		}
	}

	// 8. "rva\0" 可选音量块
	if br.remainingBytes() >= 0x08 && (br.peek(32)&hcaChunkMask) == 0x72766100 {
		br.skip(32)
		h.rvaVolume = math.Float32frombits(br.read(32))
	} else {
		h.rvaVolume = 1.0
	}

	// 9. "comm" 可选注释块
	if br.remainingBytes() >= 0x05 && (br.peek(32)&hcaChunkMask) == 0x636F6D6D {
		br.skip(32)
		commLen := int(br.read(8))
		if commLen > br.remainingBytes() {
			return errors.New("HCA comm 区块越界")
		}
		if commLen > 0 {
			cbuf := make([]byte, commLen)
			for i := 0; i < commLen; i++ {
				cbuf[i] = byte(br.read(8))
			}
			h.comment = strings.TrimRight(string(cbuf), "\x00")
		}
	}

	// 额外合法性校验
	if h.frameSize < hcaMinFrameSize || h.frameSize > hcaMaxFrameSize {
		return fmt.Errorf("无效的 HCA 帧大小: %d", h.frameSize)
	}
	if h.version <= hcaVersionV200 {
		if h.minResolution != 1 || h.maxResolution != 15 {
			return errors.New("HCA v2 分辨率参数无效")
		}
	} else if h.minResolution > h.maxResolution || h.maxResolution > 15 {
		return errors.New("HCA v3 分辨率参数无效")
	}

	if h.trackCount == 0 {
		h.trackCount = 1
	}
	if h.trackCount > h.channels {
		return errors.New("HCA 轨道数超过声道数")
	}
	if h.totalBandCount <= 0 || h.totalBandCount > hcaSamplesPerSubframe ||
		h.baseBandCount+h.stereoBandCount > h.totalBandCount ||
		h.baseBandCount+h.stereoBandCount == 0 ||
		h.stereoBandCount > h.baseBandCount ||
		h.bandsPerHFRGroup > hcaSamplesPerSubframe {
		return errors.New("HCA 频带配置无效")
	}
	if h.msStereo != 0 {
		return errors.New("暂不支持 MS-Stereo 模式的 HCA 音频")
	}

	if h.bandsPerHFRGroup > 0 {
		rem := h.totalBandCount - h.baseBandCount - h.stereoBandCount
		h.hfrGroupCount = (rem + h.bandsPerHFRGroup - 1) / h.bandsPerHFRGroup
	}

	// 初始化各声道类型与编码频带数
	var chTypes [hcaMaxChannels]hcaChannelType
	hcaSetupChannelTypes(h.channels, h.trackCount, int(h.channelConfig), h.stereoBandCount, chTypes[:])
	for i := 0; i < h.channels; i++ {
		chStereo := h.stereoBandCount
		if chTypes[i] == hcaChStereoSecondary {
			chStereo = 0
		}
		h.ch[i].chType = chTypes[i]
		h.ch[i].codedCount = h.baseBandCount + chStereo
	}

	h.random = hcaDefaultRandom
	if err := hcaInitATH(h.athCurve[:], h.athType, uint32(h.sampleRate)); err != nil {
		return err
	}
	if err := hcaInitCipher(h.cipherTable[:], h.ciphType, h.keycode); err != nil {
		return err
	}
	h.blockBuf = make([]byte, h.frameSize)
	h.valid = true
	return nil
}

// SetKey 设置 56 位 HCA 解密密钥（仅对 ciph_type == 56 生效）。
func (h *HCADecoder) SetKey(keycode uint64) {
	if h == nil {
		return
	}
	h.keycode = keycode
	if h.valid {
		_ = hcaInitCipher(h.cipherTable[:], h.ciphType, h.keycode)
	}
}

// Info 返回当前已解析的 HCA 音频元数据。
func (h *HCADecoder) Info() HCAInfo {
	info := HCAInfo{
		Version:           h.version,
		HeaderSize:        h.headerSize,
		SampleRate:        h.sampleRate,
		Channels:          h.channels,
		BlockSize:         h.frameSize,
		BlockCount:        h.frameCount,
		EncoderDelay:      h.encoderDelay,
		EncoderPadding:    h.encoderPadding,
		LoopEnabled:       h.loopFlag,
		LoopStartBlock:    h.loopStartFrame,
		LoopEndBlock:      h.loopEndFrame,
		LoopStartDelay:    h.loopStartDelay,
		LoopEndPadding:    h.loopEndPadding,
		SamplesPerBlock:   hcaSamplesPerFrame,
		Comment:           h.comment,
		EncryptionEnabled: h.ciphType == 56,
		Ambisonics:        (h.channelConfig & hcaChannelConfigAmbisonics) != 0,
	}
	totalSamples := int64(h.frameCount)*hcaSamplesPerFrame - int64(h.encoderDelay) - int64(h.encoderPadding)
	if totalSamples < 0 {
		totalSamples = 0
	}
	info.SampleCount = totalSamples
	if h.loopFlag {
		ls := int64(h.loopStartFrame)*hcaSamplesPerFrame - int64(h.encoderDelay) + int64(h.loopStartDelay)
		le := int64(h.loopEndFrame)*hcaSamplesPerFrame - int64(h.encoderDelay) + int64(hcaSamplesPerFrame-h.loopEndPadding)
		if ls < 0 {
			ls = 0
		}
		if le > ls {
			info.LoopStartSample = ls
			info.LoopEndSample = le
		} else {
			info.LoopEnabled = false
		}
	}
	return info
}

// Reset 重置内部伪随机数与 IMDCT 历史重叠缓冲（用于重新从头或跳转解码）。
func (h *HCADecoder) Reset() {
	if h == nil || !h.valid {
		return
	}
	h.random = hcaDefaultRandom
	for i := 0; i < h.channels; i++ {
		clear(h.ch[i].imdctPrevious[:])
	}
}

// DecodeBlock 解码单个 HCA 数据帧（不会修改调用方传入的 raw 切片）。
func (h *HCADecoder) DecodeBlock(raw []byte) error {
	if h == nil || !h.valid {
		return errors.New("HCA 解码器未初始化")
	}
	if len(raw) < h.frameSize {
		return errors.New("HCA 帧数据长度不足")
	}
	copy(h.blockBuf, raw[:h.frameSize])
	buf := h.blockBuf

	if buf[0] != 0xFF || buf[1] != 0xFF {
		return errors.New("HCA 帧同步字错误")
	}
	if hcaCRC16(buf) != 0 {
		return errors.New("HCA 帧 CRC16 校验失败")
	}
	if h.ciphType != 0 {
		for i := range buf {
			buf[i] = h.cipherTable[buf[i]]
		}
	}

	var br hcaBitReader
	br.init(buf)
	br.skip(16) // sync 0xFFFF

	acceptableNoiseLevel := br.read(9)
	evaluationBoundary := br.read(7)
	packedNoiseLevel := (acceptableNoiseLevel << 8) - evaluationBoundary

	for c := 0; c < h.channels; c++ {
		ch := &h.ch[c]
		if err := hcaUnpackScalefactors(ch, &br, h.hfrGroupCount, h.version); err != nil {
			return err
		}
		if err := hcaUnpackIntensity(ch, &br, h.hfrGroupCount, h.version); err != nil {
			return err
		}
		hcaCalculateResolution(ch, packedNoiseLevel, h.athCurve[:], h.minResolution, h.maxResolution)
		hcaCalculateGain(ch)
	}

	for sf := 0; sf < hcaSubframes; sf++ {
		for c := 0; c < h.channels; c++ {
			hcaDequantizeCoefficients(&h.ch[c], &br, sf)
		}
	}

	hfrChannels := h.channels
	if (h.channelConfig & hcaChannelConfigAmbisonics) != 0 {
		hfrChannels = 1
	}

	for sf := 0; sf < hcaSubframes; sf++ {
		for c := 0; c < hfrChannels; c++ {
			hcaReconstructNoise(&h.ch[c], h.minResolution, h.msStereo, &h.random, sf)
			hcaReconstructHighFrequency(&h.ch[c], h.hfrGroupCount, h.bandsPerHFRGroup, h.stereoBandCount, h.baseBandCount, h.totalBandCount, h.version, sf)
		}
		if h.stereoBandCount > 0 {
			for c := 0; c < h.channels-1; c++ {
				hcaApplyIntensityStereo(&h.ch[c], &h.ch[c+1], sf, h.baseBandCount, h.totalBandCount)
				hcaApplyMSStereo(&h.ch[c], &h.ch[c+1], h.msStereo, h.baseBandCount, sf)
			}
		}
		for c := 0; c < h.channels; c++ {
			hcaIMDCTTransform(&h.ch[c], sf)
		}
	}
	return nil
}

// ReadInterleavedFloat32 将最近一次 DecodeBlock 的 1024 帧交错写入 dst（长度须 >= 1024 * channels）。
func (h *HCADecoder) ReadInterleavedFloat32(dst []float32) {
	chCount := h.channels
	idx := 0
	for sf := 0; sf < hcaSubframes; sf++ {
		for j := 0; j < hcaSamplesPerSubframe; j++ {
			for c := 0; c < chCount; c++ {
				dst[idx] = h.ch[c].wave[sf][j]
				idx++
			}
		}
	}
}

func hcaInitATH(athCurve []uint8, athType int, sampleRate uint32) error {
	switch athType {
	case 0:
		clear(athCurve)
		return nil
	case 1:
		var acc uint32
		for i := 0; i < hcaSamplesPerSubframe; i++ {
			acc += sampleRate
			idx := acc >> 13
			if idx >= 654 {
				for j := i; j < hcaSamplesPerSubframe; j++ {
					athCurve[j] = 0xFF
				}
				break
			}
			athCurve[i] = hcaATHBaseCurve[idx]
		}
		return nil
	default:
		return fmt.Errorf("不支持的 HCA ATH 类型: %d", athType)
	}
}

func hcaCipherInit56Sub(key byte) [16]byte {
	var r [16]byte
	mul := int((key&1)<<3) | 5
	add := int(key&0x0E) | 1
	k := int(key >> 4)
	for i := 0; i < 16; i++ {
		k = (k*mul + add) & 0x0F
		r[i] = byte(k)
	}
	return r
}

func hcaInitCipher(table []uint8, ciphType int, keycode uint64) error {
	if ciphType == 56 && keycode == 0 {
		ciphType = 0
	}
	switch ciphType {
	case 0:
		for i := 0; i < 256; i++ {
			table[i] = byte(i)
		}
	case 1:
		v := 0
		for i := 1; i < 255; i++ {
			v = (v*13 + 11) & 0xFF
			if v == 0 || v == 0xFF {
				v = (v*13 + 11) & 0xFF
			}
			table[i] = byte(v)
		}
		table[0] = 0
		table[0xFF] = 0xFF
	case 56:
		if keycode != 0 {
			keycode--
		}
		var kc [7]byte
		for i := 0; i < 7; i++ {
			kc[i] = byte(keycode & 0xFF)
			keycode >>= 8
		}
		seed := [16]byte{
			kc[1], kc[1] ^ kc[6], kc[2] ^ kc[3], kc[2],
			kc[2] ^ kc[1], kc[3] ^ kc[4], kc[3], kc[3] ^ kc[2],
			kc[4] ^ kc[5], kc[4], kc[4] ^ kc[3], kc[5] ^ kc[6],
			kc[5], kc[5] ^ kc[4], kc[6] ^ kc[1], kc[6],
		}
		baseR := hcaCipherInit56Sub(kc[0])
		var base [256]byte
		for r := 0; r < 16; r++ {
			baseC := hcaCipherInit56Sub(seed[r])
			nb := baseR[r] << 4
			for c := 0; c < 16; c++ {
				base[r*16+c] = nb | baseC[c]
			}
		}
		x := 0
		pos := 1
		for i := 0; i < 256; i++ {
			x = (x + 17) & 0xFF
			if base[x] != 0 && base[x] != 0xFF {
				table[pos] = base[x]
				pos++
			}
		}
		table[0] = 0
		table[0xFF] = 0xFF
	default:
		return fmt.Errorf("不支持的 HCA 加密类型: %d", ciphType)
	}
	return nil
}

func hcaSetupChannelTypes(channels, trackCount, channelConfig, stereoBandCount int, out []hcaChannelType) {
	chPerTrack := channels / trackCount
	if stereoBandCount <= 0 || chPerTrack <= 1 {
		return
	}
	for t := 0; t < trackCount; t++ {
		ct := out[t*chPerTrack:]
		switch chPerTrack {
		case 2:
			ct[0], ct[1] = hcaChStereoPrimary, hcaChStereoSecondary
		case 3:
			ct[0], ct[1], ct[2] = hcaChStereoPrimary, hcaChStereoSecondary, hcaChDiscrete
		case 4:
			ct[0], ct[1] = hcaChStereoPrimary, hcaChStereoSecondary
			if channelConfig == 0 {
				ct[2], ct[3] = hcaChStereoPrimary, hcaChStereoSecondary
			} else {
				ct[2], ct[3] = hcaChDiscrete, hcaChDiscrete
			}
		case 5:
			ct[0], ct[1], ct[2] = hcaChStereoPrimary, hcaChStereoSecondary, hcaChDiscrete
			if channelConfig <= 2 {
				ct[3], ct[4] = hcaChStereoPrimary, hcaChStereoSecondary
			} else {
				ct[3], ct[4] = hcaChDiscrete, hcaChDiscrete
			}
		case 6:
			ct[0], ct[1] = hcaChStereoPrimary, hcaChStereoSecondary
			ct[2], ct[3] = hcaChDiscrete, hcaChDiscrete
			ct[4], ct[5] = hcaChStereoPrimary, hcaChStereoSecondary
		case 7:
			ct[0], ct[1] = hcaChStereoPrimary, hcaChStereoSecondary
			ct[2], ct[3] = hcaChDiscrete, hcaChDiscrete
			ct[4], ct[5] = hcaChStereoPrimary, hcaChStereoSecondary
			ct[6] = hcaChDiscrete
		case 8:
			ct[0], ct[1] = hcaChStereoPrimary, hcaChStereoSecondary
			ct[2], ct[3] = hcaChDiscrete, hcaChDiscrete
			ct[4], ct[5] = hcaChStereoPrimary, hcaChStereoSecondary
			ct[6], ct[7] = hcaChStereoPrimary, hcaChStereoSecondary
		}
	}
}

func hcaUnpackScalefactors(ch *hcaChannelState, br *hcaBitReader, hfrGroupCount int, version uint16) error {
	csCount := ch.codedCount
	hsCount := hfrGroupCount
	if ch.chType == hcaChStereoSecondary || hfrGroupCount == 0 || version <= hcaVersionV200 {
		hsCount = 0
	}
	sfCount := csCount + hsCount
	deltaBits := int(br.read(3))

	if deltaBits >= 6 {
		val := uint8(br.read(6))
		ch.scalefactors[0] = val
		for i := 1; i < sfCount; i++ {
			ch.scalefactors[i] = uint8(br.read(6))
		}
	} else if deltaBits > 0 {
		expectedDelta := (1 << uint(deltaBits)) - 1
		val := int(br.read(6))
		ch.scalefactors[0] = uint8(val)
		for i := 1; i < sfCount; i++ {
			delta := int(br.read(deltaBits))
			if delta == expectedDelta {
				val = int(br.read(6))
			} else {
				nextVal := val + (delta - (expectedDelta >> 1))
				if nextVal < 0 || nextVal >= 64 {
					return errors.New("HCA 尺度因子差分越界")
				}
				val = nextVal & 0x3F
			}
			ch.scalefactors[i] = uint8(val)
		}
	} else {
		clear(ch.scalefactors[:])
	}

	// v3.0 将 HFR 尺度因子平移至数组末尾以对齐高频重建访问位置
	for i := hsCount; i > 0; i-- {
		ch.scalefactors[hcaSamplesPerSubframe-1-hsCount+i] = ch.scalefactors[csCount-1+i]
	}
	return nil
}

func hcaUnpackIntensity(ch *hcaChannelState, br *hcaBitReader, hfrGroupCount int, version uint16) error {
	if ch.chType == hcaChStereoSecondary {
		if version <= hcaVersionV200 {
			val := uint8(br.peek(4))
			ch.intensity[0] = val
			if val < 15 {
				br.skip(4)
				for i := 1; i < hcaSubframes; i++ {
					ch.intensity[i] = uint8(br.read(4))
				}
			}
		} else {
			val := int(br.peek(4))
			if val < 15 {
				br.skip(4)
				deltaBits := int(br.read(2))
				ch.intensity[0] = uint8(val)
				if deltaBits == 3 {
					for i := 1; i < hcaSubframes; i++ {
						ch.intensity[i] = uint8(br.read(4))
					}
				} else {
					bmax := (2 << uint(deltaBits)) - 1
					bits := deltaBits + 1
					for i := 1; i < hcaSubframes; i++ {
						delta := int(br.read(bits))
						if delta == bmax {
							val = int(br.read(4))
						} else {
							val = val - (bmax >> 1) + delta
							if val < 0 || val > 15 {
								return errors.New("HCA 立体声强度差分越界")
							}
						}
						ch.intensity[i] = uint8(val)
					}
				}
			} else {
				br.skip(4)
				for i := 0; i < hcaSubframes; i++ {
					ch.intensity[i] = 7
				}
			}
		}
		return nil
	}

	if version <= hcaVersionV200 && hfrGroupCount > 0 {
		hfrScales := ch.scalefactors[hcaSamplesPerSubframe-hfrGroupCount:]
		for i := 0; i < hfrGroupCount; i++ {
			hfrScales[i] = uint8(br.read(6))
		}
	}
	return nil
}

func hcaCalculateResolution(ch *hcaChannelState, packedNoiseLevel uint32, athCurve []uint8, minRes, maxRes uint8) {
	crCount := ch.codedCount
	noiseCount := 0
	validCount := 0

	for i := 0; i < crCount; i++ {
		var newRes uint8
		sf := ch.scalefactors[i]
		if sf > 0 {
			noiseLevel := int(athCurve[i]) + int((packedNoiseLevel+uint32(i))>>8)
			curvePos := noiseLevel + 1 - ((5 * int(sf)) >> 1)
			switch {
			case curvePos < 0:
				newRes = 15
			case curvePos <= 65:
				newRes = hcaInvertTable[curvePos]
			default:
				newRes = 0
			}
			if newRes > maxRes {
				newRes = maxRes
			} else if newRes < minRes {
				newRes = minRes
			}
			if newRes < 1 {
				ch.noises[noiseCount] = uint8(i)
				noiseCount++
			} else {
				ch.noises[hcaSamplesPerSubframe-1-validCount] = uint8(i)
				validCount++
			}
		}
		ch.resolution[i] = newRes
	}
	ch.noiseCount = noiseCount
	ch.validCount = validCount
	clear(ch.resolution[crCount:])
}

func hcaCalculateGain(ch *hcaChannelState) {
	for i := 0; i < ch.codedCount; i++ {
		ch.gain[i] = hcaScalingTable[ch.scalefactors[i]] * hcaRangeTable[ch.resolution[i]]
	}
}

func hcaDequantizeCoefficients(ch *hcaChannelState, br *hcaBitReader, sf int) {
	ccCount := ch.codedCount
	spec := ch.spectra[sf][:]

	for i := 0; i < ccCount; i++ {
		res := ch.resolution[i]
		bits := int(hcaMaxBitTable[res])
		code := br.read(bits)

		var qc float32
		if res > 7 {
			signedCode := (1 - int((code&1)<<1)) * int(code>>1)
			if signedCode == 0 {
				br.skip(-1)
			}
			qc = float32(signedCode)
		} else {
			idx := (int(res) << 4) + int(code)
			br.skip(int(hcaReadBitTable[idx]) - bits)
			qc = hcaReadValTable[idx]
		}
		spec[i] = ch.gain[i] * qc
	}
	clear(spec[ccCount:])
}

func hcaReconstructNoise(ch *hcaChannelState, minRes, msStereo uint8, randomP *uint32, sf int) {
	if minRes > 0 || ch.validCount == 0 || ch.noiseCount == 0 {
		return
	}
	if msStereo != 0 && ch.chType != hcaChStereoPrimary {
		return
	}
	rnd := *randomP
	spec := ch.spectra[sf][:]
	for i := 0; i < ch.noiseCount; i++ {
		rnd = 0x343FD*rnd + 0x269EC3
		rndOut := int((rnd >> 16) & 0x7FFF)
		rndIdx := hcaSamplesPerSubframe - ch.validCount + ((rndOut * ch.validCount) >> 15)
		targetIdx := int(ch.noises[i])
		sourceIdx := int(ch.noises[rndIdx])

		scIdx := int(ch.scalefactors[targetIdx]) - int(ch.scalefactors[sourceIdx]) + 62
		if scIdx < 0 {
			scIdx = 0
		} else if scIdx >= len(hcaScaleConvTable) {
			scIdx = len(hcaScaleConvTable) - 1
		}
		spec[targetIdx] = hcaScaleConvTable[scIdx] * spec[sourceIdx]
	}
	*randomP = rnd
}

func hcaReconstructHighFrequency(ch *hcaChannelState, hfrGroupCount, bandsPerHFRGroup, stereoBandCount, baseBandCount, totalBandCount int, version uint16, sf int) {
	if bandsPerHFRGroup == 0 || ch.chType == hcaChStereoSecondary || hfrGroupCount <= 0 {
		return
	}
	startBand := stereoBandCount + baseBandCount
	highband := startBand
	lowband := startBand - 1
	hfrScales := ch.scalefactors[hcaSamplesPerSubframe-hfrGroupCount:]

	groupLimit := hfrGroupCount
	if version > hcaVersionV200 {
		groupLimit = hfrGroupCount >> 1
	}

	spec := ch.spectra[sf][:]
	for group := 0; group < hfrGroupCount; group++ {
		lowbandAdj := 1
		if group < groupLimit {
			lowbandAdj = -1
		}
		if highband >= totalBandCount || lowband < 0 {
			break
		}
		for i := 0; i < bandsPerHFRGroup; i++ {
			if highband >= totalBandCount || lowband < 0 {
				break
			}
			scIdx := int(hfrScales[group]) - int(ch.scalefactors[lowband]) + 63
			if scIdx < 0 {
				scIdx = 0
			} else if scIdx >= len(hcaScaleConvTable) {
				scIdx = len(hcaScaleConvTable) - 1
			}
			spec[highband] = hcaScaleConvTable[scIdx] * spec[lowband]
			highband++
			lowband += lowbandAdj
		}
	}
	if highband > 0 && highband-1 < hcaSamplesPerSubframe {
		spec[highband-1] = 0
	}
}

func hcaApplyIntensityStereo(chL, chR *hcaChannelState, sf, baseBandCount, totalBandCount int) {
	if chL.chType != hcaChStereoPrimary {
		return
	}
	ratioL := hcaIntensityRatioTable[chR.intensity[sf]&0x0F]
	ratioR := 2.0 - ratioL
	spL := chL.spectra[sf][:]
	spR := chR.spectra[sf][:]
	for band := baseBandCount; band < totalBandCount; band++ {
		v := spL[band]
		spL[band] = v * ratioL
		spR[band] = v * ratioR
	}
}

func hcaApplyMSStereo(chL, chR *hcaChannelState, msStereo uint8, baseBandCount, sf int) {
	if msStereo == 0 || chL.chType != hcaChStereoPrimary {
		return
	}
	const ratio float32 = 0.707106769084930419921875 // 1 / sqrt(2)
	spL := chL.spectra[sf][:]
	spR := chR.spectra[sf][:]
	for band := 0; band < baseBandCount; band++ {
		l := (spL[band] + spR[band]) * ratio
		r := (spL[band] - spR[band]) * ratio
		spL[band] = l
		spR[band] = r
	}
}

func hcaIMDCTTransform(ch *hcaChannelState, sf int) {
	const (
		size = hcaSamplesPerSubframe
		half = size / 2
	)

	// 1. 预旋转蝶形变换（7 轮交替后结果落在 ch.temp）
	temp1 := ch.spectra[sf][:]
	temp2 := ch.temp[:]
	count1 := 1
	count2 := half
	for lv := 0; lv < hcaMDCTBits; lv++ {
		sIdx := 0
		d1 := 0
		d2 := count2
		for j := 0; j < count1; j++ {
			for k := 0; k < count2; k++ {
				a := temp1[sIdx]
				b := temp1[sIdx+1]
				sIdx += 2
				temp2[d1] = a + b
				temp2[d2] = a - b
				d1++
				d2++
			}
			d1 += count2
			d2 += count2
		}
		temp1, temp2 = temp2, temp1
		count1 <<= 1
		count2 >>= 1
	}

	// 2. DCT-IV 主旋转蝶形（7 轮交替后结果回到 ch.spectra[sf]）
	temp1 = ch.temp[:]
	temp2 = ch.spectra[sf][:]
	count1 = half
	count2 = 1
	for lv := 0; lv < hcaMDCTBits; lv++ {
		sinTbl := hcaSinTables[lv][:]
		cosTbl := hcaCosTables[lv][:]
		tIdx := 0
		s1 := 0
		s2 := count2
		d1 := 0
		d2 := count2*2 - 1
		for j := 0; j < count1; j++ {
			for k := 0; k < count2; k++ {
				a := temp1[s1]
				b := temp1[s2]
				s1++
				s2++
				sv := sinTbl[tIdx]
				cv := cosTbl[tIdx]
				tIdx++
				temp2[d1] = a*sv - b*cv
				temp2[d2] = a*cv + b*sv
				d1++
				d2--
			}
			s1 += count2
			s2 += count2
			d1 += count2
			d2 += count2 * 3
		}
		temp1, temp2 = temp2, temp1
		count1 >>= 1
		count2 <<= 1
	}

	// 3. 加窗与重叠相加输出时域波形
	dct := ch.spectra[sf][:]
	prev := ch.imdctPrevious[:]
	wave := ch.wave[sf][:]
	for i := 0; i < half; i++ {
		wave[i] = hcaIMDCTWindow[i]*dct[i+half] + prev[i]
		wave[i+half] = hcaIMDCTWindow[i+half]*dct[size-1-i] - prev[i+half]
		prev[i] = hcaIMDCTWindow[size-1-i] * dct[half-i-1]
		prev[i+half] = hcaIMDCTWindow[half-i-1] * dct[i]
	}
}

// HCAStream 为面向音频播放器的只读流式 CRI HCA 解码器，完整实现 mygo/audio.Decoder 接口。
type HCAStream struct {
	data      []byte
	dec       HCADecoder
	info      HCAInfo
	total     int64 // 有效输出总帧数（已扣 delay/padding）
	pos       int64 // 当前已输出到的逻辑帧位置
	nextBlock int   // 下一个待解码的 HCA 块索引
	discard   int   // 当前块解码后需丢弃的前置帧数（用于 delay 与精准 seek）
	blockPCM  []float32
	pcmOffset int // blockPCM 中待读取的起始样本下标
	pcmAvail  int // blockPCM 中剩余可读样本数
	lastErr   error
}

// NewHCAStream 基于完整的只读 HCA 字节流创建支持随机定位与循环播放的流式解码器。
func NewHCAStream(hcaData []byte) (*HCAStream, error) {
	if len(hcaData) < 0x18 {
		return nil, errors.New("HCA 音频数据长度不足")
	}
	s := &HCAStream{data: hcaData}
	if err := s.dec.DecodeHeader(hcaData); err != nil {
		return nil, err
	}
	info := s.dec.Info()
	// 按实际流长度兜底修正可用块数
	if info.BlockSize > 0 {
		availBlocks := (len(hcaData) - info.HeaderSize) / info.BlockSize
		if availBlocks < info.BlockCount {
			info.BlockCount = availBlocks
			samples := int64(availBlocks)*int64(info.SamplesPerBlock) - int64(info.EncoderDelay) - int64(info.EncoderPadding)
			if samples < 0 {
				samples = 0
			}
			info.SampleCount = samples
		}
	}
	if info.SampleCount <= 0 || info.BlockCount <= 0 {
		return nil, errors.New("HCA 音频不含有效音频帧")
	}
	s.info = info
	s.total = info.SampleCount
	s.discard = info.EncoderDelay
	s.blockPCM = make([]float32, hcaSamplesPerFrame*info.Channels)
	return s, nil
}

// SampleRate 返回音频采样率（Hz）。
func (s *HCAStream) SampleRate() int { return s.info.SampleRate }

// Channels 返回声道数。
func (s *HCAStream) Channels() int { return s.info.Channels }

// Len 返回有效采样帧总数。
func (s *HCAStream) Len() int64 { return s.total }

// Info 返回解析后的 HCA 元数据。
func (s *HCAStream) Info() HCAInfo { return s.info }

// SetPosition 将解码位置精确定位到指定逻辑采样帧，并预热前一块 IMDCT 缓冲以消除跳播爆音。
func (s *HCAStream) SetPosition(frame int64) error {
	if frame < 0 {
		frame = 0
	}
	if frame > s.total {
		frame = s.total
	}
	s.pos = frame
	s.pcmOffset = 0
	s.pcmAvail = 0
	s.lastErr = nil

	if frame >= s.total {
		s.nextBlock = s.info.BlockCount
		s.discard = 0
		return nil
	}

	rawFrame := frame + int64(s.info.EncoderDelay)
	targetBlock := int(rawFrame / hcaSamplesPerFrame)
	inBlockSkip := int(rawFrame % hcaSamplesPerFrame)

	s.dec.Reset()
	// 预先解码目标块的前一块以恢复 IMDCT 重叠相加历史状态，避免跳转或无缝循环处产生杂音
	if targetBlock > 0 && targetBlock-1 < s.info.BlockCount {
		off := s.info.HeaderSize + (targetBlock-1)*s.info.BlockSize
		if off+s.info.BlockSize <= len(s.data) {
			_ = s.dec.DecodeBlock(s.data[off : off+s.info.BlockSize])
		}
	}
	s.nextBlock = targetBlock
	s.discard = inBlockSkip
	return nil
}

// Read 解码下一段交错 float32 样本至 buf（保证返回整帧样本数），到达末尾返回 io.EOF。
func (s *HCAStream) Read(buf []float32) (int, error) {
	ch := s.info.Channels
	if ch <= 0 || len(buf) < ch {
		return 0, nil
	}
	maxSamples := (len(buf) / ch) * ch
	written := 0

	for written < maxSamples {
		if s.pos >= s.total {
			if written == 0 {
				return 0, io.EOF
			}
			return written, nil
		}
		if s.pcmAvail == 0 {
			if err := s.decodeNextBlock(); err != nil {
				if written > 0 {
					return written, nil
				}
				return 0, err
			}
			continue
		}

		// 限制不超过总有效帧数，自动截断末尾 EncoderPadding
		remSamples := int(min(s.total-s.pos, int64(s.pcmAvail/ch))) * ch
		if remSamples <= 0 {
			s.pos = s.total
			if written == 0 {
				return 0, io.EOF
			}
			return written, nil
		}
		need := min(maxSamples-written, remSamples)
		copy(buf[written:written+need], s.blockPCM[s.pcmOffset:s.pcmOffset+need])
		written += need
		s.pcmOffset += need
		s.pcmAvail -= need
		s.pos += int64(need / ch)
	}
	return written, nil
}

func (s *HCAStream) decodeNextBlock() error {
	if s.nextBlock >= s.info.BlockCount {
		s.pos = s.total
		return io.EOF
	}
	off := s.info.HeaderSize + s.nextBlock*s.info.BlockSize
	if off+s.info.BlockSize > len(s.data) {
		s.pos = s.total
		return io.EOF
	}
	if err := s.dec.DecodeBlock(s.data[off : off+s.info.BlockSize]); err != nil {
		s.lastErr = err
		return err
	}
	s.nextBlock++
	s.dec.ReadInterleavedFloat32(s.blockPCM)

	frames := hcaSamplesPerFrame
	skip := 0
	if s.discard > 0 {
		if s.discard >= frames {
			s.discard -= frames
			s.pcmOffset = 0
			s.pcmAvail = 0
			return nil
		}
		skip = s.discard
		s.discard = 0
	}
	s.pcmOffset = skip * s.info.Channels
	s.pcmAvail = (frames - skip) * s.info.Channels
	return nil
}

// DecodeHCAToWAV 将完整 CRI HCA 字节流纯 Go 解码为标准 16-bit PCM WAV 文件字节。
func DecodeHCAToWAV(hcaData []byte) ([]byte, error) {
	stream, err := NewHCAStream(hcaData)
	if err != nil {
		return nil, err
	}
	info := stream.Info()
	ch := info.Channels
	sr := info.SampleRate
	totalSamples := info.SampleCount * int64(ch)
	dataBytes := totalSamples * 2
	if dataBytes < 0 || dataBytes > 0x7FFFFFF0-44 {
		return nil, errors.New("WAV 导出体积超出 32 位 RIFF 上限")
	}

	out := make([]byte, 44+int(dataBytes))
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+dataBytes))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16) // PCM fmt chunk size
	binary.LittleEndian.PutUint16(out[20:22], 1)  // PCM format
	binary.LittleEndian.PutUint16(out[22:24], uint16(ch))
	binary.LittleEndian.PutUint32(out[24:28], uint32(sr))
	binary.LittleEndian.PutUint32(out[28:32], uint32(sr*ch*2))
	binary.LittleEndian.PutUint16(out[32:34], uint16(ch*2))
	binary.LittleEndian.PutUint16(out[34:36], 16) // bits per sample
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(dataBytes))

	fbuf := make([]float32, hcaSamplesPerFrame*ch)
	writePos := 44
	for {
		n, rErr := stream.Read(fbuf)
		for i := 0; i < n && writePos+2 <= len(out); i++ {
			v := int32(fbuf[i] * 32768.0)
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			binary.LittleEndian.PutUint16(out[writePos:writePos+2], uint16(int16(v)))
			writePos += 2
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			return nil, rErr
		}
	}
	// 按实际写入字节数精确修正 RIFF 与 data 块头
	actualDataBytes := writePos - 44
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+actualDataBytes))
	binary.LittleEndian.PutUint32(out[40:44], uint32(actualDataBytes))
	return out[:writePos], nil
}
