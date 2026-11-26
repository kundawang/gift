package gift

import (
	"image"
	"image/color"
	"image/draw"
	"runtime"
	"testing"
)

func TestDeinterlace(t *testing.T) {
	testData := []struct {
		desc       string
		field      Field
		srcb, dstb image.Rectangle
		srcPix     []uint8
		dstPix     []uint8
	}{
		{
			"even field: missing row between gray 10 and 30 becomes 20",
			EvenField,
			image.Rect(0, 0, 4, 3),
			image.Rect(0, 0, 4, 3),
			[]uint8{
				10, 10, 10, 10,
				77, 77, 77, 77,
				30, 30, 30, 30,
			},
			[]uint8{
				10, 10, 10, 10,
				20, 20, 20, 20,
				30, 30, 30, 30,
			},
		},
		{
			"odd field: even-field pixels are never mixed in",
			OddField,
			image.Rect(0, 0, 4, 3),
			image.Rect(0, 0, 4, 3),
			[]uint8{
				10, 10, 10, 10,
				77, 77, 77, 77,
				30, 30, 30, 30,
			},
			[]uint8{
				77, 77, 77, 77,
				77, 77, 77, 77,
				77, 77, 77, 77,
			},
		},
		{
			"even field: diagonal structure is reconstructed along its direction",
			EvenField,
			image.Rect(0, 0, 5, 3),
			image.Rect(0, 0, 5, 3),
			[]uint8{
				100, 0, 0, 0, 0,
				77, 77, 77, 77, 77,
				0, 0, 100, 0, 0,
			},
			[]uint8{
				100, 0, 0, 0, 0,
				100, 100, 0, 0, 0,
				0, 0, 100, 0, 0,
			},
		},
		{
			"even field: vertical boundary keeps the vertical direction",
			EvenField,
			image.Rect(0, 0, 4, 3),
			image.Rect(0, 0, 4, 3),
			[]uint8{
				50, 50, 200, 200,
				77, 77, 77, 77,
				50, 50, 200, 200,
			},
			[]uint8{
				50, 50, 200, 200,
				50, 50, 200, 200,
				50, 50, 200, 200,
			},
		},
		{
			"even field: moving block, dropped field values never leak",
			EvenField,
			image.Rect(0, 0, 4, 3),
			image.Rect(0, 0, 4, 3),
			[]uint8{
				200, 200, 0, 0,
				77, 77, 77, 77,
				0, 0, 200, 200,
			},
			[]uint8{
				200, 200, 0, 0,
				200, 200, 200, 200,
				0, 0, 200, 200,
			},
		},
		{
			"even field: interior missing row and bottom replication",
			EvenField,
			image.Rect(0, 0, 1, 4),
			image.Rect(0, 0, 1, 4),
			[]uint8{10, 20, 30, 40},
			[]uint8{10, 20, 30, 30},
		},
		{
			"odd field: top replication and interior missing row",
			OddField,
			image.Rect(0, 0, 1, 4),
			image.Rect(0, 0, 1, 4),
			[]uint8{10, 20, 30, 40},
			[]uint8{20, 20, 30, 40},
		},
		{
			"even field: one-row-high image is copied",
			EvenField,
			image.Rect(0, 0, 1, 1),
			image.Rect(0, 0, 1, 1),
			[]uint8{55},
			[]uint8{55},
		},
		{
			"odd field: one-row-high image is copied",
			OddField,
			image.Rect(0, 0, 1, 1),
			image.Rect(0, 0, 1, 1),
			[]uint8{55},
			[]uint8{55},
		},
		{
			"even field: non-zero bounds use parity relative to bounds min",
			EvenField,
			image.Rect(-2, -3, 1, 1),
			image.Rect(0, 0, 3, 4),
			[]uint8{
				10, 10, 10,
				20, 20, 20,
				30, 30, 30,
				40, 40, 40,
			},
			[]uint8{
				10, 10, 10,
				20, 20, 20,
				30, 30, 30,
				30, 30, 30,
			},
		},
		{
			"empty image does not panic",
			EvenField,
			image.Rect(0, 0, 0, 0),
			image.Rect(0, 0, 0, 0),
			[]uint8{},
			[]uint8{},
		},
		{
			"invalid field value is treated as even field",
			Field(42),
			image.Rect(0, 0, 4, 3),
			image.Rect(0, 0, 4, 3),
			[]uint8{
				10, 10, 10, 10,
				77, 77, 77, 77,
				30, 30, 30, 30,
			},
			[]uint8{
				10, 10, 10, 10,
				20, 20, 20, 20,
				30, 30, 30, 30,
			},
		},
	}

	for _, d := range testData {
		src := image.NewGray(d.srcb)
		src.Pix = d.srcPix

		f := Deinterlace(d.field)
		dst := image.NewGray(f.Bounds(src.Bounds()))
		f.Draw(dst, src, nil)

		if !checkBoundsAndPix(dst.Bounds(), d.dstb, dst.Pix, d.dstPix) {
			t.Errorf("test [%s] failed: %#v, %#v", d.desc, dst.Bounds(), dst.Pix)
		}
	}
}

func TestDeinterlaceSourceUnchanged(t *testing.T) {
	srcb := image.Rect(0, 0, 4, 3)
	src := image.NewGray(srcb)
	src.Pix = []uint8{
		200, 200, 0, 0,
		77, 77, 77, 77,
		0, 0, 200, 200,
	}
	original := make([]uint8, len(src.Pix))
	copy(original, src.Pix)

	for _, field := range []Field{EvenField, OddField} {
		f := Deinterlace(field)
		dst := image.NewGray(f.Bounds(srcb))
		f.Draw(dst, src, &Options{Parallelization: true})
		if !checkBoundsAndPix(src.Bounds(), srcb, src.Pix, original) {
			t.Errorf("source modified for field %d: %#v", field, src.Pix)
		}
	}
}

func TestDeinterlaceTransparentEdges(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	src.Pix = []uint8{
		255, 0, 0, 255, 0, 0, 0, 0,
		77, 77, 77, 77, 77, 77, 77, 77,
		0, 0, 255, 255, 0, 255, 0, 128,
	}
	original := make([]uint8, len(src.Pix))
	copy(original, src.Pix)

	f := Deinterlace(EvenField)
	dst := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(dst, src, nil)

	// Kept rows are passed through byte for byte.
	for _, off := range []int{0, 2 * 2 * 4} {
		for k := 0; k < 2*4; k++ {
			if dst.Pix[off+k] != original[off+k] {
				t.Fatalf("kept row modified at offset %d: %#v", off, dst.Pix)
			}
		}
	}
	// No pixel of the dropped (odd) field may leak into the reconstruction.
	for y := 1; y < 3; y += 2 {
		for x := 0; x < 2; x++ {
			i := (y*2 + x) * 4
			for k := 0; k < 4; k++ {
				if dst.Pix[i+k] == 77 {
					t.Fatalf("dropped-field value leaked at (%d,%d): %#v", x, y, dst.Pix)
				}
			}
		}
	}
	// Reconstructed alpha must stay between the alphas of the kept neighbours.
	midRightAlpha := dst.Pix[(1*2+1)*4+3]
	if midRightAlpha < 128 || midRightAlpha > 255 {
		t.Errorf("reconstructed alpha out of range: %d", midRightAlpha)
	}
	if !checkBoundsAndPix(src.Bounds(), src.Bounds(), src.Pix, original) {
		t.Errorf("source modified: %#v", src.Pix)
	}
}

// genericImage is an image.Image without any of the specialized draw.Image
// types, forcing the generic pixel getter/setter paths.
type genericImage struct {
	img image.Image
}

func (g genericImage) ColorModel() color.Model { return g.img.ColorModel() }
func (g genericImage) Bounds() image.Rectangle { return g.img.Bounds() }
func (g genericImage) At(x, y int) color.Color { return g.img.At(x, y) }

func runDeinterlace(t *testing.T, src image.Image, field Field, parallel bool) *image.NRGBA {
	t.Helper()
	f := Deinterlace(field)
	dst := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(dst, src, &Options{Parallelization: parallel})
	return dst
}

func TestDeinterlaceImageTypes(t *testing.T) {
	r := image.Rect(0, 0, 4, 5)
	ref := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			alpha := uint8(255)
			if (x+y)%3 == 0 {
				alpha = 64
			}
			ref.Set(x, y, color.NRGBA{
				R: uint8(20 * x),
				G: uint8(10 + 20*y),
				B: uint8(100 + 10*x),
				A: alpha,
			})
		}
	}

	rgba := image.NewRGBA(r)
	draw.Draw(rgba, r, ref, r.Min, draw.Src)

	gray := image.NewGray(r)
	draw.Draw(gray, r, ref, r.Min, draw.Src)

	gray16 := image.NewGray16(r)
	draw.Draw(gray16, r, ref, r.Min, draw.Src)

	ycbcr := image.NewYCbCr(r, image.YCbCrSubsampleRatio444)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.YCbCrModel.Convert(ref.At(x, y)).(color.YCbCr)
			yi := ycbcr.YOffset(x, y)
			ci := ycbcr.COffset(x, y)
			ycbcr.Y[yi] = c.Y
			ycbcr.Cb[ci] = c.Cb
			ycbcr.Cr[ci] = c.Cr
		}
	}

	paletted := image.NewPaletted(r, color.Palette{
		color.NRGBA{0, 0, 0, 255},
		color.NRGBA{80, 110, 100, 255},
		color.NRGBA{60, 90, 130, 64},
		color.NRGBA{255, 255, 255, 255},
	})
	draw.Draw(paletted, r, ref, r.Min, draw.Src)

	images := map[string]image.Image{
		"NRGBA":    ref,
		"RGBA":     rgba,
		"Gray":     gray,
		"Gray16":   gray16,
		"YCbCr":    ycbcr,
		"Paletted": paletted,
		"generic":  genericImage{ref},
	}

	for name, src := range images {
		serial := runDeinterlace(t, src, EvenField, false)
		parallel := runDeinterlace(t, src, EvenField, true)

		if !serial.Bounds().Eq(r) {
			t.Errorf("%s: unexpected bounds %#v", name, serial.Bounds())
		}
		if !checkBoundsAndPix(serial.Bounds(), parallel.Bounds(), serial.Pix, parallel.Pix) {
			t.Errorf("%s: serial and parallel results differ", name)
		}

		// Kept rows must be passed through unchanged (no other field mixed in).
		if name == "NRGBA" {
			for _, keptY := range []int{0, 2, 4} {
				i0 := (keptY - r.Min.Y) * r.Dx() * 4
				for k := 0; k < r.Dx()*4; k++ {
					if serial.Pix[i0+k] != ref.Pix[i0+k] {
						t.Errorf("%s: kept row %d modified", name, keptY)
						break
					}
				}
			}
		}

		// The odd field on a one-row-high image falls back to a plain copy.
		oneRow := image.NewNRGBA(image.Rect(0, 0, 3, 1))
		oneRow.Pix = []uint8{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255}
		out := runDeinterlace(t, oneRow, OddField, true)
		if !checkBoundsAndPix(out.Bounds(), oneRow.Bounds(), out.Pix, oneRow.Pix) {
			t.Errorf("%s: odd-field one-row copy failed: %#v", name, out.Pix)
		}
	}
}

func TestDeinterlaceParallelDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-3, -5, 9, 7))
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			src.Set(x, y, color.NRGBA{
				R: uint8(17*x + 31*y),
				G: uint8(13*y + 7),
				B: uint8(23*x + 5),
				A: uint8(128 + 4*x),
			})
		}
	}

	references := map[Field][]uint8{}
	oldProcs := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(oldProcs)

	for _, procs := range []int{1, 2, 4, 8} {
		runtime.GOMAXPROCS(procs)
		for _, field := range []Field{EvenField, OddField} {
			dst := runDeinterlace(t, src, field, true)
			ref, ok := references[field]
			if !ok {
				ref = make([]uint8, len(dst.Pix))
				copy(ref, dst.Pix)
				references[field] = ref
				continue
			}
			if !checkBoundsAndPix(dst.Bounds(), dst.Bounds(), dst.Pix, ref) {
				t.Fatalf("non-deterministic output for procs=%d field=%d", procs, field)
			}
		}
	}
}

func TestDeinterlaceFilterChain(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 6, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			src.Set(x, y, color.NRGBA{uint8(30 * x), uint8(50 * y), 100, 255})
		}
	}

	g := New(
		Deinterlace(EvenField),
		Pixelate(2),
	)
	if !g.Bounds(src.Bounds()).Eq(src.Bounds()) {
		t.Fatalf("chain changed bounds: %#v", g.Bounds(src.Bounds()))
	}
	dst := image.NewNRGBA(g.Bounds(src.Bounds()))
	g.Draw(dst, src)
	if len(dst.Pix) != len(src.Pix) {
		t.Fatalf("unexpected output size: %d vs %d", len(dst.Pix), len(src.Pix))
	}
}
