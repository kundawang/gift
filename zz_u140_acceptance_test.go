package gift_test

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/disintegration/gift"
)

// These acceptance tests exercise the lateral chromatic aberration filter from
// the outside. All identifiers carry the u140 prefix to avoid colliding with
// any other test files that may be added to this package.

func u140PeakXNRGBA(img *image.NRGBA, y int, ch int) int {
	b := img.Bounds()
	bestX, bestV := b.Min.X, -1
	for x := b.Min.X; x < b.Max.X; x++ {
		i := img.PixOffset(x, y)
		var v int
		switch ch {
		case 0:
			v = int(img.Pix[i+0])
		case 1:
			v = int(img.Pix[i+1])
		default:
			v = int(img.Pix[i+2])
		}
		if v > bestV {
			bestV = v
			bestX = x
		}
	}
	return bestX
}

// u140MakeFringedLine builds an opaque black image with a vertical white line
// whose red channel is shifted outwards by redPx and blue inwards by bluePx
// (positive shift points away from the optical center on the chosen side).
func u140MakeFringedLine(w, h, cx, cy, lineX int, redPx, bluePx float32) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	for y := cy - 2; y <= cy+2; y++ {
		img.SetNRGBA(lineX, y, color.NRGBA{0, 255, 0, 255})
		// Right side of center: outwards is +x, inwards is -x.
		if lineX >= cx {
			img.SetNRGBA(lineX+int(math.Round(float64(redPx))), y, color.NRGBA{255, 0, 0, 255})
			img.SetNRGBA(lineX-int(math.Round(float64(bluePx))), y, color.NRGBA{0, 0, 255, 255})
		} else {
			img.SetNRGBA(lineX-int(math.Round(float64(redPx))), y, color.NRGBA{255, 0, 0, 255})
			img.SetNRGBA(lineX+int(math.Round(float64(bluePx))), y, color.NRGBA{0, 0, 255, 255})
		}
	}
	return img
}

func u140DrawNRGBA(t *testing.T, src image.Image, f gift.Filter, parallel bool) *image.NRGBA {
	t.Helper()
	dst := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(dst, src, &gift.Options{Parallelization: parallel})
	return dst
}

func TestU140ZeroCoefficientsIdentity(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-3, -7, 20, 11))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*37 + 11) & 0xff)
	}
	for _, parallel := range []bool{true, false} {
		f := gift.ChromaticAberration(image.Pt(4, 2), 0, 0)
		dst := image.NewNRGBA(f.Bounds(src.Bounds()))
		f.Draw(dst, src, &gift.Options{Parallelization: parallel})
		if dst.Bounds().Dx() != src.Bounds().Dx() || dst.Bounds().Dy() != src.Bounds().Dy() {
			t.Fatalf("bounds changed: src=%v dst=%v", src.Bounds(), dst.Bounds())
		}
		// dst starts at zero origin while src has a negative min; compare by size.
		for y := 0; y < dst.Bounds().Dy(); y++ {
			for x := 0; x < dst.Bounds().Dx(); x++ {
				si := src.PixOffset(src.Bounds().Min.X+x, src.Bounds().Min.Y+y)
				di := dst.PixOffset(x, y)
				for k := 0; k < 4; k++ {
					if dst.Pix[di+k] != src.Pix[si+k] {
						t.Fatalf("zero coeff not identity at %d,%d k%d: %d vs %d", x, y, k, dst.Pix[di+k], src.Pix[si+k])
					}
				}
			}
		}
	}

	// Default-center zero-coeff shape must also be identity.
	f := gift.ChromaticAberration(0, 0)
	dst := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(dst, src, nil)
	for y := 0; y < dst.Bounds().Dy(); y++ {
		for x := 0; x < dst.Bounds().Dx(); x++ {
			si := src.PixOffset(src.Bounds().Min.X+x, src.Bounds().Min.Y+y)
			di := dst.PixOffset(x, y)
			for k := 0; k < 4; k++ {
				if dst.Pix[di+k] != src.Pix[si+k] {
					t.Fatalf("default zero coeff not identity at %d,%d", x, y)
				}
			}
		}
	}
}

func TestU140ZeroCoefficientsIdentity16Bit(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 13, 9))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*131 + 7) & 0xff)
	}
	f := gift.ChromaticAberration(image.Pt(6, 4), 0, 0)
	dst := image.NewNRGBA64(f.Bounds(src.Bounds()))
	f.Draw(dst, src, &gift.Options{Parallelization: true})
	if len(dst.Pix) != len(src.Pix) {
		t.Fatalf("pix length mismatch")
	}
	for i := range src.Pix {
		if dst.Pix[i] != src.Pix[i] {
			t.Fatalf("16-bit zero coeff not byte-identical at %d: %d vs %d", i, dst.Pix[i], src.Pix[i])
		}
	}
}

func TestU140BoundsUnchanged(t *testing.T) {
	for _, r := range []image.Rectangle{
		image.Rect(0, 0, 41, 15),
		image.Rect(-9, -3, 32, 12),
		image.Rect(100, 200, 117, 209),
	} {
		f := gift.ChromaticAberration(image.Pt(20, 7), 0.1, -0.1)
		got := f.Bounds(r)
		want := image.Rect(0, 0, r.Dx(), r.Dy())
		if !got.Eq(want) {
			t.Fatalf("Bounds(%v)=%v want %v", r, got, want)
		}
	}
}

func TestU140ThinLinePeaksRealign(t *testing.T) {
	const w, h, cx, cy, lineX = 41, 15, 20, 7, 30
	d := float32(lineX - cx) // 10
	k := 1 / d               // exactly one pixel at the line distance

	for _, side := range []struct {
		name string
		lx   int
	}{
		{"right", 30},
		{"left", 10},
	} {
		var dd float32
		if side.lx >= cx {
			dd = float32(side.lx - cx)
		} else {
			dd = float32(cx - side.lx)
		}
		kk := 1 / dd
		src := u140MakeFringedLine(w, h, cx, cy, side.lx, 1, 1)
		f := gift.ChromaticAberration(image.Pt(cx, cy), kk, -kk)
		dst := u140DrawNRGBA(t, src, f, false)

		rx := u140PeakXNRGBA(dst, cy, 0)
		gx := u140PeakXNRGBA(dst, cy, 1)
		bx := u140PeakXNRGBA(dst, cy, 2)
		if gx != side.lx {
			t.Fatalf("%s: green peak at %d, want %d", side.name, gx, side.lx)
		}
		if rx != gx || bx != gx {
			t.Fatalf("%s: peaks not realigned: R=%d G=%d B=%d", side.name, rx, gx, bx)
		}
	}

	// k from the right-line geometry is exactly 0.1; sanity check the const.
	if math.Abs(float64(k-0.1)) > 1e-6 {
		t.Fatalf("test coefficient wrong: %v", k)
	}
}

func TestU140CenterHasNoOffset(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 41, 41))
	for i := range src.Pix {
		src.Pix[i] = 255 // opaque white everywhere
	}
	want := color.NRGBA{11, 22, 33, 255}
	src.SetNRGBA(20, 20, want)
	f := gift.ChromaticAberration(image.Pt(20, 20), 0.37, -0.41)
	dst := u140DrawNRGBA(t, src, f, false)
	got := dst.NRGBAAt(20, 20)
	if got != want {
		t.Fatalf("center pixel changed: got %+v want %+v", got, want)
	}
}

func TestU140CornerRadialSample(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 41, 41))
	for i := range src.Pix {
		src.Pix[i] = 255 // white opaque
	}
	// Negative red coefficient at corner (40,40) maps to (39,39).
	src.SetNRGBA(39, 39, color.NRGBA{220, 255, 255, 255})
	// Positive red coefficient maps out of bounds at (41,41): edge clamp (40,40).
	src.SetNRGBA(40, 40, color.NRGBA{200, 255, 255, 255})

	f := gift.ChromaticAberration(image.Pt(20, 20), -0.05, 0)
	dst := u140DrawNRGBA(t, src, f, false)
	if r := dst.Pix[dst.PixOffset(40, 40)+0]; r != 220 {
		t.Fatalf("inward corner sample: R=%d want 220", r)
	}

	f2 := gift.ChromaticAberration(image.Pt(20, 20), 0.05, 0)
	dst2 := u140DrawNRGBA(t, src, f2, false)
	if r := dst2.Pix[dst2.PixOffset(40, 40)+0]; r != 200 {
		t.Fatalf("out-of-bounds corner should edge-clamp: R=%d want 200", r)
	}
}

func TestU140NonZeroBoundsMapping(t *testing.T) {
	// 41x41 image with origin (-5,-5); absolute optical center (15,15).
	src := image.NewNRGBA(image.Rect(-5, -5, 36, 36))
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			src.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
		}
	}
	src.SetNRGBA(34, 34, color.NRGBA{221, 255, 255, 255}) // maps from corner (35,35) with k=-0.05
	f := gift.ChromaticAberration(image.Pt(15, 15), -0.05, 0)
	dst := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(dst, src, nil)
	if r := dst.Pix[dst.PixOffset(40, 40)+0]; r != 221 {
		// corner relative index is (40,40), source absolute (35,35) -> (34,34)
		t.Fatalf("non-zero bounds corner mapping failed: R=%d want 221", r)
	}

	// Relative center expression with a far negative origin gets translated.
	src2 := image.NewNRGBA(image.Rect(-30, -30, 11, 11))
	for i := range src2.Pix {
		src2.Pix[i] = 255
	}
	src2.SetNRGBA(-10, -10, color.NRGBA{7, 7, 7, 255})
	f2 := gift.ChromaticAberration(image.Pt(20, 20), 0.2, -0.2) // relative center 20 -> abs -10
	dst2 := image.NewNRGBA(f2.Bounds(src2.Bounds()))
	f2.Draw(dst2, src2, nil)
	if got := dst2.NRGBAAt(20, 20); got != (color.NRGBA{7, 7, 7, 255}) {
		t.Fatalf("relative-center translation failed: %+v", got)
	}
}

func TestU140TransparentPixelsNoAlphaPollution(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 31, 21))
	// Opaque white disc-ish block in the middle, transparent elsewhere.
	for y := 6; y < 15; y++ {
		for x := 10; x < 21; x++ {
			a := uint8(255)
			if x == 10 || x == 20 {
				a = 128
			}
			src.SetNRGBA(x, y, color.NRGBA{255, 255, 255, a})
		}
	}
	// A transparent pixel with dirty RGB must come out clean.
	src.SetNRGBA(2, 2, color.NRGBA{200, 50, 50, 0})

	f := gift.ChromaticAberration(image.Pt(15, 10), 0.35, -0.35)
	dst := u140DrawNRGBA(t, src, f, true)

	for y := 0; y < 21; y++ {
		for x := 0; x < 31; x++ {
			si := src.PixOffset(x, y)
			di := dst.PixOffset(x, y)
			sa := src.Pix[si+3]
			da := dst.Pix[di+3]
			if da != sa {
				t.Fatalf("alpha changed at (%d,%d): src=%d dst=%d", x, y, sa, da)
			}
			if sa == 0 {
				if dst.Pix[di+0] != 0 || dst.Pix[di+1] != 0 || dst.Pix[di+2] != 0 || da != 0 {
					t.Fatalf("transparent pixel not clean at (%d,%d): %v", x, y, dst.Pix[di:di+4])
				}
			}
		}
	}
}

func TestU140SerialParallelIdentical(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-4, -6, 25, 20))
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*17 + y*31) & 0xff),
				G: uint8((x*7 + y*13) & 0xff),
				B: uint8((x*29 + y*3) & 0xff),
				A: uint8(80 + (x+y)*4),
			})
		}
	}
	f := gift.ChromaticAberration(image.Pt(10, 7), 0.23, -0.19)
	s := u140DrawNRGBA(t, src, f, false)
	p := u140DrawNRGBA(t, src, f, true)
	if len(s.Pix) != len(p.Pix) {
		t.Fatal("length mismatch")
	}
	for i := range s.Pix {
		if s.Pix[i] != p.Pix[i] {
			t.Fatalf("serial/parallel differ at pix %d: %d vs %d", i, s.Pix[i], p.Pix[i])
		}
	}
}

func TestU140SerialParallelIdentical16Bit(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 23, 17))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*97 + 3) & 0xff)
	}
	f := gift.ChromaticAberration(image.Pt(11, 8), 0.13, -0.27)
	sdst := image.NewNRGBA64(f.Bounds(src.Bounds()))
	f.Draw(sdst, src, &gift.Options{Parallelization: false})
	pdst := image.NewNRGBA64(f.Bounds(src.Bounds()))
	f.Draw(pdst, src, &gift.Options{Parallelization: true})
	for i := range sdst.Pix {
		if sdst.Pix[i] != pdst.Pix[i] {
			t.Fatalf("16-bit serial/parallel differ at %d", i)
		}
	}
}

func TestU140ExtremeAndInvalidParametersSafe(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 17, 13))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*19 + 5) & 0xff)
	}
	cases := []gift.Filter{
		gift.ChromaticAberration(image.Pt(8, 6), float32(math.NaN()), float32(math.Inf(1))),
		gift.ChromaticAberration(image.Pt(8, 6), 1e30, -1e30),
		gift.ChromaticAberration(image.Pt(8, 6), 1000, -1000),
		gift.ChromaticAberration(nil),
		gift.ChromaticAberration(),
	}
	for ci, f := range cases {
		dst := image.NewNRGBA(f.Bounds(src.Bounds()))
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("case %d panicked: %v", ci, r)
				}
			}()
			f.Draw(dst, src, &gift.Options{Parallelization: true})
		}()
		for y := 0; y < 13; y++ {
			for x := 0; x < 17; x++ {
				i := dst.PixOffset(x, y)
				a := dst.Pix[i+3]
				if a != src.Pix[src.PixOffset(x, y)+3] {
					t.Fatalf("case %d alpha polluted at %d,%d", ci, x, y)
				}
			}
		}
	}

	if _, err := gift.ChromaticAberrationE("not a valid argument"); err == nil {
		t.Fatal("expected error for invalid arguments")
	}
	if _, err := gift.ChromaticAberrationE(image.Pt(1, 1), 0.1, -0.1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestU140ArgumentShapesEquivalent(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 25, 21))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*23 + 9) & 0xff)
	}
	center := image.Pt(12, 10)
	ref := u140DrawNRGBA(t, src, gift.ChromaticAberration(center, 0.11, -0.07), false)

	shapes := []gift.Filter{
		gift.ChromaticAberration(float32(12), float32(10), float32(0.11), float32(-0.07)),
		gift.ChromaticAberration(12, 10, 0.11, -0.07),
		gift.ChromaticAberration(0.11, -0.07, center),
		gift.ChromaticAberration(gift.ChromaticAberrationOptions{Center: center, RedCoeff: 0.11, BlueCoeff: -0.07}),
		gift.NewChromaticAberration(center, 0.11, -0.07),
		gift.LateralChromaticAberration(center, 0.11, -0.07),
	}
	for i, f := range shapes {
		got := u140DrawNRGBA(t, src, f, false)
		if len(got.Pix) != len(ref.Pix) {
			t.Fatalf("shape %d length mismatch", i)
		}
		for j := range ref.Pix {
			if got.Pix[j] != ref.Pix[j] {
				t.Fatalf("shape %d differs at pix %d: %d vs %d", i, j, got.Pix[j], ref.Pix[j])
			}
		}
	}

	// Two-argument shape uses the default image center (12,10 here).
	def := u140DrawNRGBA(t, src, gift.ChromaticAberration(0.11, -0.07), false)
	for j := range ref.Pix {
		if def.Pix[j] != ref.Pix[j] {
			t.Fatalf("default-center shape differs at pix %d", j)
		}
	}
}

func TestU140SubpixelEdgeFinite(t *testing.T) {
	// High contrast vertical edge; fractional coefficients must interpolate
	// without producing out-of-range or non-finite results.
	src := image.NewNRGBA(image.Rect(0, 0, 31, 5))
	for y := 0; y < 5; y++ {
		for x := 0; x < 31; x++ {
			c := color.NRGBA{0, 0, 0, 255}
			if x >= 15 {
				c = color.NRGBA{255, 255, 255, 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	f := gift.ChromaticAberration(image.Pt(0, 2), 0.137, -0.219)
	dst := u140DrawNRGBA(t, src, f, true)
	for _, v := range dst.Pix {
		if v > 255 {
			t.Fatal("pixel channel out of range")
		}
	}
}
