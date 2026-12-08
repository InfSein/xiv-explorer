package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// windowsIconSizes 定义嵌入 Windows 安装包 .ico 所需的标准多尺寸图标列表。
var windowsIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

// pngToICO 将 PNG 字节编码为包含多尺寸 PNG 载荷的 Windows .ico 文件。
func pngToICO(src []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}

	payloads := make([][]byte, len(windowsIconSizes))
	for i, size := range windowsIconSizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, resizeSquare(img, size)); err != nil {
			return nil, err
		}
		payloads[i] = buf.Bytes()
	}

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(windowsIconSizes))})
	offset := 6 + 16*len(windowsIconSizes)
	for i, size := range windowsIconSizes {
		dim := byte(size)
		if size >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(payloads[i])), uint32(offset)})
		offset += len(payloads[i])
	}
	for _, p := range payloads {
		out.Write(p)
	}
	return out.Bytes(), nil
}

// resizeSquare 使用区域平均缩放（缩小）或双线性插值（放大）将图像缩放到 size×size。
func resizeSquare(img image.Image, size int) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	if w == 0 || h == 0 || size <= 0 {
		return dst
	}

	sx, sy := float64(w)/float64(size), float64(h)/float64(size)
	at := func(x, y int) (float64, float64, float64, float64) {
		cx := b.Min.X + min(max(x, 0), w-1)
		cy := b.Min.Y + min(max(y, 0), h-1)
		c := color.NRGBAModel.Convert(img.At(cx, cy)).(color.NRGBA)
		a := float64(c.A)
		return float64(c.R) * a, float64(c.G) * a, float64(c.B) * a, a
	}

	for dy := range size {
		for dx := range size {
			var r, g, bl, a, weight float64
			if sx >= 1 && sy >= 1 {
				x0, x1 := float64(dx)*sx, float64(dx+1)*sx
				y0, y1 := float64(dy)*sy, float64(dy+1)*sy
				for iy := int(math.Floor(y0)); iy < int(math.Ceil(y1)); iy++ {
					wy := min(float64(iy+1), y1) - max(float64(iy), y0)
					for ix := int(math.Floor(x0)); ix < int(math.Ceil(x1)); ix++ {
						wx := min(float64(ix+1), x1) - max(float64(ix), x0)
						ww := wx * wy
						pr, pg, pb, pa := at(ix, iy)
						r += pr * ww
						g += pg * ww
						bl += pb * ww
						a += pa * ww
						weight += ww
					}
				}
			} else {
				fx := (float64(dx)+0.5)*sx - 0.5
				fy := (float64(dy)+0.5)*sy - 0.5
				x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
				tx, ty := fx-float64(x0), fy-float64(y0)
				for j, wy := range [2]float64{1 - ty, ty} {
					for i, wx := range [2]float64{1 - tx, tx} {
						ww := wx * wy
						pr, pg, pb, pa := at(x0+i, y0+j)
						r += pr * ww
						g += pg * ww
						bl += pb * ww
						a += pa * ww
						weight += ww
					}
				}
			}
			if weight == 0 || a <= 0 {
				continue
			}
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: uint8(min(255, math.Round(r/a))),
				G: uint8(min(255, math.Round(g/a))),
				B: uint8(min(255, math.Round(bl/a))),
				A: uint8(min(255, math.Round(a/weight))),
			})
		}
	}
	return dst
}
