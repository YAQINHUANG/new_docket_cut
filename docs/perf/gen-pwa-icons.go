// 生成 PWA 图标 PNG（192/512/512-maskable/180）从 favicon.svg 风格的紫色闪电图标
// 用法: go run docs/perf/gen-pwa-icons.go
//go:build ignore

package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
)

// iconSVGPath 是 favicon 的简化路径，绘制时用纯色填充
// 为简化，这里直接画一个紫色圆角矩形 + 白色播放三角形作为 PWA 图标
func drawIcon(size int, maskable bool) image.Image {
	bg := color.RGBA{0x0a, 0x0a, 0x0a, 0xff}
	purple := color.RGBA{0x86, 0x3b, 0xff, 0xff}
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	// maskable 需要安全区（中心 80%），所以图标元素画小一些
	margin := size / 10 // 10% 边距
	if maskable {
		margin = size / 5 // 20% 安全区边距
	}
	iconSize := size - margin*2
	iconX := margin
	iconY := margin

	// 画紫色圆角方块背景
	for y := iconY; y < iconY+iconSize; y++ {
		for x := iconX; x < iconX+iconSize; x++ {
			// 圆角：四角不画
			dx := x - iconX
			dy := y - iconY
			r := iconSize / 6
			if dx < r && dy < r && (r-dx)*(r-dx)+(r-dy)*(r-dy) > r*r {
				continue
			}
			if dx > iconSize-r && dy < r && (dx-iconSize+r)*(dx-iconSize+r)+(r-dy)*(r-dy) > r*r {
				continue
			}
			if dx < r && dy > iconSize-r && (r-dx)*(r-dx)+(dy-iconSize+r)*(dy-iconSize+r) > r*r {
				continue
			}
			if dx > iconSize-r && dy > iconSize-r && (dx-iconSize+r)*(dx-iconSize+r)+(dy-iconSize+r)*(dy-iconSize+r) > r*r {
				continue
			}
			img.Set(x, y, purple)
		}
	}

	// 画白色播放三角形（居中）
	cx := size / 2
	cy := size / 2
	triH := iconSize / 3
	triW := iconSize / 3
	// 三角形顶点：左上、左下、右中
	for y := cy - triH/2; y < cy+triH/2; y++ {
		// 每行的宽度按高度比例
		progress := float64(y-(cy-triH/2)) / float64(triH)
		width := int(float64(triW) * progress)
		if width < 1 {
			continue
		}
		for x := cx - triW/4; x < cx-triW/4+width; x++ {
			if x >= 0 && x < size && y >= 0 && y < size {
				img.Set(x, y, white)
			}
		}
	}
	return img
}

func main() {
	outDir := filepath.Join("web", "public")
	sizes := []struct {
		name string
		size int
		mask bool
	}{
		{"icon-192.png", 192, false},
		{"icon-512.png", 512, false},
		{"icon-512-maskable.png", 512, true},
		{"icon-180.png", 180, false},
	}
	for _, s := range sizes {
		f, err := os.Create(filepath.Join(outDir, s.name))
		if err != nil {
			panic(err)
		}
		if err := png.Encode(f, drawIcon(s.size, s.mask)); err != nil {
			f.Close()
			panic(err)
		}
		f.Close()
	}
}
