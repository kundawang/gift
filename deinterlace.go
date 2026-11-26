package gift

import (
	"image"
	"image/draw"
)

// Field selects one of the two interlaced fields to keep during deinterlacing.
type Field int

// Interlaced video fields. Rows are numbered relative to the image top.
const (
	// EvenField keeps the even rows (0, 2, 4, ...) of the image.
	EvenField Field = iota
	// OddField keeps the odd rows (1, 3, 5, ...) of the image.
	OddField
)

// elaDirections is the ordered set of horizontal displacements inspected by
// the edge line average algorithm. The order is fixed so that equal costs
// always resolve to the same direction, giving deterministic output that does
// not depend on the number of worker goroutines.
var elaDirections = [5]int{-2, -1, 0, 1, 2}

// elaLuma returns the perceptual luminance of a pixel, matching the weights
// used by the grayscale conversion in this package.
func elaLuma(px pixel) float32 {
	return 0.299*px.r + 0.587*px.g + 0.114*px.b
}

type deinterlaceFilter struct {
	field Field
}

func (p *deinterlaceFilter) Bounds(srcBounds image.Rectangle) (dstBounds image.Rectangle) {
	dstBounds = image.Rect(0, 0, srcBounds.Dx(), srcBounds.Dy())
	return
}

func (p *deinterlaceFilter) Draw(dst draw.Image, src image.Image, options *Options) {
	if options == nil {
		options = &defaultOptions
	}

	srcb := src.Bounds()
	dstb := dst.Bounds()
	if srcb.Dx() <= 0 || srcb.Dy() <= 0 {
		return
	}

	// Locate the first row that belongs to the selected field. If the field
	// has no rows in this image (for example an odd field of a one-row-high
	// image), there is nothing to reconstruct from and the source is copied.
	firstKept := srcb.Min.Y
	if p.field == OddField {
		firstKept++
	}
	if firstKept > srcb.Max.Y-1 {
		copyimage(dst, src, options)
		return
	}

	pixGetter := newPixelGetter(src)
	pixSetter := newPixelSetter(dst)

	parallelize(options.Parallelization, srcb.Min.Y, srcb.Max.Y, func(start, stop int) {
		// Three rotating row buffers are enough: every processed row only
		// needs itself (when kept) and its immediate kept neighbours above
		// and below.
		rowBuf := make([]pixel, srcb.Dx())
		upperBuf := make([]pixel, srcb.Dx())
		lowerBuf := make([]pixel, srcb.Dx())

		// nearestKept returns the closest row belonging to the selected
		// field, clamped to the image bounds.
		nearestKept := func(y int) int {
			if y < firstKept {
				return firstKept
			}
			if y > srcb.Max.Y-1 {
				y = srcb.Max.Y - 1
			}
			if (y-srcb.Min.Y)%2 != int(p.field) {
				y--
				if y < firstKept {
					y = firstKept
				}
			}
			return y
		}

		for y := start; y < stop; y++ {
			dsty := dstb.Min.Y + y - srcb.Min.Y

			if (y-srcb.Min.Y)%2 == int(p.field) {
				// Kept row: pass its pixels through unchanged.
				pixGetter.getPixelRow(y, &rowBuf)
				pixSetter.setPixelRow(dsty, rowBuf)
				continue
			}

			upperY := nearestKept(y - 1)
			lowerY := nearestKept(y + 1)
			pixGetter.getPixelRow(upperY, &upperBuf)
			pixGetter.getPixelRow(lowerY, &lowerBuf)

			if upperY == lowerY {
				// Top or bottom missing row with no kept row on one side:
				// extend the nearest kept row instead of inventing data.
				pixSetter.setPixelRow(dsty, upperBuf)
				continue
			}

			// Interior missing row. The two kept rows are two lines apart,
			// so the missing line is reconstructed from their structure
			// without pulling in pixels from the other temporal field.
			left := srcb.Min.X
			right := srcb.Max.X - 1
			for i := 0; i < srcb.Dx(); i++ {
				x := left + i

				bestDir := elaDirections[0]
				bestCost := float32(1 << 30)
				for _, d := range elaDirections {
					xu := x + d
					if xu < left {
						xu = left
					} else if xu > right {
						xu = right
					}
					xl := x - d
					if xl < left {
						xl = left
					} else if xl > right {
						xl = right
					}
					pu := upperBuf[xu-left]
					pl := lowerBuf[xl-left]
					cost := absf32(elaLuma(pu)-elaLuma(pl)) + absf32(pu.a-pl.a)
					if cost < bestCost {
						bestCost = cost
						bestDir = d
					}
				}

				xu := x + bestDir
				if xu < left {
					xu = left
				} else if xu > right {
					xu = right
				}
				xl := x - bestDir
				if xl < left {
					xl = left
				} else if xl > right {
					xl = right
				}
				pu := upperBuf[xu-left]
				pl := lowerBuf[xl-left]
				rowBuf[i] = pixel{
					r: (pu.r + pl.r) * 0.5,
					g: (pu.g + pl.g) * 0.5,
					b: (pu.b + pl.b) * 0.5,
					a: (pu.a + pl.a) * 0.5,
				}
			}
			pixSetter.setPixelRow(dsty, rowBuf)
		}
	})
}

// Deinterlace creates a single-field deinterlacing filter.
//
// Interlaced video stores two temporal fields in one frame: the even field in
// the even rows and the odd field in the odd rows. Displaying such a frame
// directly produces comb-like artifacts along moving edges.
//
// The filter keeps the rows of the selected field untouched and reconstructs
// every missing row from the structural direction between the two adjacent
// kept rows using edge line average (ELA). The output image has the same
// bounds as the source; pixels of the other temporal field are never mixed
// into the result.
//
// field must be either EvenField or OddField; any other value is treated as
// EvenField.
//
// Example:
//
//	// Keep the even field and reconstruct the odd rows.
//	g := gift.New(
//		gift.Deinterlace(gift.EvenField),
//	)
//	dst := image.NewRGBA(g.Bounds(src.Bounds()))
//	g.Draw(dst, src)
func Deinterlace(field Field) Filter {
	if field != OddField {
		field = EvenField
	}
	return &deinterlaceFilter{
		field: field,
	}
}
