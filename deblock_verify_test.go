package gift_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"runtime"
	"testing"

	"github.com/disintegration/gift"
)

// dbkTwoBlockGray builds a w x h Gray image whose columns left of edge hold
// lv and columns from edge hold rv.
func dbkTwoBlockGray(w, h, edge int, lv, rv byte) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := lv
			if x >= edge {
				v = rv
			}
			img.Pix[y*img.Stride+x] = v
		}
	}
	return img
}

// The two adjacent constant 8x8 blocks 100 and 104 must see their boundary
// step reduced, while pixels away from the boundary stay byte identical.
func TestDbkFixed8SoftStepShrinks(t *testing.T) {
	src := dbkTwoBlockGray(16, 8, 8, 100, 104)
	original := append([]byte(nil), src.Pix...)

	f := gift.Deblock(8, 8, 0, 0, float32(1))
	dst := image.NewGray(f.Bounds(src.Bounds()))
	f.Draw(dst, src, &gift.Options{Parallelization: false})

	if !dst.Bounds().Eq(image.Rect(0, 0, 16, 8)) {
		t.Fatalf("unexpected bounds: %v", dst.Bounds())
	}

	// Source must be untouched.
	if !bytes.Equal(src.Pix, original) {
		t.Fatalf("source image was modified")
	}

	// Boundary difference strictly shrinks.
	for y := 0; y < 8; y++ {
		l := dst.GrayAt(7, y).Y
		r := dst.GrayAt(8, y).Y
		diff := int(r) - int(l)
		if diff < 0 {
			diff = -diff
		}
		if diff >= 4 {
			t.Fatalf("row %d: boundary difference did not shrink: %d (%d,%d)", y, diff, l, r)
		}
	}

	// At full strength the two boundary pixels meet at the 102 midpoint.
	if got := dst.GrayAt(7, 0).Y; got != 102 {
		t.Errorf("left boundary pixel = %d, want 102", got)
	}
	if got := dst.GrayAt(8, 0).Y; got != 102 {
		t.Errorf("right boundary pixel = %d, want 102", got)
	}

	// Every pixel except the two boundary-adjacent columns is unchanged.
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			if x == 7 || x == 8 {
				continue
			}
			i := y*dst.Stride + x
			if dst.Pix[i] != original[i] {
				t.Errorf("far pixel (%d,%d) changed: %d -> %d", x, y, original[i], dst.Pix[i])
			}
		}
	}
}

// Strength zero must be an exact identity, byte for byte.
func TestDbkStrengthZeroIdentity(t *testing.T) {
	src := dbkTwoBlockGray(16, 16, 8, 100, 104)
	for _, ctor := range []gift.Filter{
		gift.Deblock(8, 8, 0, 0, float32(0)),
		gift.Deblock(8, 8, image.Pt(0, 0), float32(0)),
		gift.Deblock(8, 8, 0, float32(0)),
		gift.Deblock(8, float32(0)),
		gift.Deblock(float32(0)),
		gift.NewDeblock(gift.DeblockConfig{BlockWidth: 8, BlockHeight: 8, Strength: 0}),
	} {
		dst := image.NewGray(ctor.Bounds(src.Bounds()))
		ctor.Draw(dst, src, nil)
		if !bytes.Equal(dst.Pix, src.Pix) {
			t.Fatalf("strength 0 is not identity via %#v\n%v\n%v", ctor, dst.Pix[:16], src.Pix[:16])
		}
	}

	// Also on arbitrary NRGBA bytes.
	rgba := image.NewNRGBA(image.Rect(0, 0, 13, 11))
	for i := range rgba.Pix {
		rgba.Pix[i] = uint8((i*37 + 11) & 0xff)
	}
	want := append([]byte(nil), rgba.Pix...)
	dst := image.NewNRGBA(rgba.Bounds())
	gift.Deblock(8, 8, 0, 0, float32(0)).Draw(dst, rgba, nil)
	if !bytes.Equal(dst.Pix, want) {
		t.Fatalf("NRGBA strength 0 not byte-identical")
	}
}

// A real 0/255 hard edge must not be smoothed like the 100/104 artifact.
func TestDbkHardEdgePreserved(t *testing.T) {
	src := dbkTwoBlockGray(16, 8, 8, 0, 255)
	f := gift.Deblock(8, 8, 0, 0, float32(1))
	dst := image.NewGray(f.Bounds(src.Bounds()))
	f.Draw(dst, src, nil)

	// The hard edge endpoints stay exactly at their source values.
	for y := 0; y < 8; y++ {
		if l := dst.GrayAt(7, y).Y; l != 0 {
			t.Errorf("hard left edge at row %d moved to %d", y, l)
		}
		if r := dst.GrayAt(8, y).Y; r != 255 {
			t.Errorf("hard right edge at row %d moved to %d", y, r)
		}
	}

	// Comparative form: the soft step loses all contrast while the hard edge
	// keeps essentially all of it.
	soft := dbkTwoBlockGray(16, 8, 8, 100, 104)
	sdst := image.NewGray(image.Rect(0, 0, 16, 8))
	f.Draw(sdst, soft, nil)
	softAfter := int(sdst.GrayAt(8, 0).Y) - int(sdst.GrayAt(7, 0).Y)
	hardAfter := int(dst.GrayAt(8, 0).Y) - int(dst.GrayAt(7, 0).Y)
	softReduction := 4 - softAfter
	hardReduction := 255 - hardAfter
	if softReduction <= 0 {
		t.Fatalf("soft edge was not reduced")
	}
	if hardReduction >= softReduction*8 {
		t.Fatalf("hard edge smoothed too aggressively: hard reduction %d vs soft %d", hardReduction, softReduction)
	}
}

// Horizontal boundaries behave like vertical ones.
func TestDbkHorizontalBoundary(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 8, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 8; x++ {
			v := byte(100)
			if y >= 8 {
				v = 104
			}
			src.Pix[y*src.Stride+x] = v
		}
	}
	dst := image.NewGray(image.Rect(0, 0, 8, 16))
	gift.Deblock(8, 8, 0, 0, float32(1)).Draw(dst, src, nil)

	if dst.GrayAt(0, 7).Y != 102 || dst.GrayAt(0, 8).Y != 102 {
		t.Fatalf("horizontal boundary not averaged: row7=%d row8=%d", dst.GrayAt(0, 7).Y, dst.GrayAt(0, 8).Y)
	}
	for y := 0; y < 16; y++ {
		if y == 7 || y == 8 {
			continue
		}
		for x := 0; x < 8; x++ {
			if dst.GrayAt(x, y).Y != src.GrayAt(x, y).Y {
				t.Fatalf("far pixel (%d,%d) changed", x, y)
			}
		}
	}
}

// A crossing of a vertical and horizontal boundary (十字角) must combine
// symmetrically and stay identical between serial and parallel runs.
func TestDbkCrossCorner(t *testing.T) {
	const n = 16
	src := image.NewGray(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			v := byte(100) // NW
			if x >= 8 {
				v += 4 // NE / SE
			}
			if y >= 8 {
				v += 8 // SW / SE
			}
			src.Pix[y*src.Stride+x] = v
		}
	}

	f := gift.Deblock(8, 8, 0, 0, 1.0)
	serial := image.NewGray(image.Rect(0, 0, n, n))
	f.Draw(serial, src, &gift.Options{Parallelization: false})
	parallel := image.NewGray(image.Rect(0, 0, n, n))
	f.Draw(parallel, src, &gift.Options{Parallelization: true})

	if !bytes.Equal(serial.Pix, parallel.Pix) {
		t.Fatalf("cross corner serial/parallel mismatch")
	}

	// The four pixels around the (8,8) crossing each receive the symmetric
	// vertical and horizontal correction and meet at 106.
	for _, p := range []image.Point{{7, 7}, {8, 7}, {7, 8}, {8, 8}} {
		if got := serial.GrayAt(p.X, p.Y).Y; got != 106 {
			t.Errorf("cross pixel %v = %d, want 106", p, got)
		}
	}

	// Deep block interiors are untouched.
	if serial.GrayAt(0, 0).Y != 100 {
		t.Errorf("NW interior changed: %d", serial.GrayAt(0, 0).Y)
	}
	if serial.GrayAt(15, 15).Y != 112 {
		t.Errorf("SE interior changed: %d", serial.GrayAt(15, 15).Y)
	}
}

// Every changed pixel on a multi-block grid must sit directly on a block
// boundary row or column.
func TestDbkOnlyBoundaryRingChanges(t *testing.T) {
	const n = 32
	src := image.NewGray(image.Rect(0, 0, n, n))
	for by := 0; by < n/8; by++ {
		for bx := 0; bx < n/8; bx++ {
			v := byte(90 + 12*bx + 7*by)
			for y := by * 8; y < by*8+8; y++ {
				for x := bx * 8; x < bx*8+8; x++ {
					src.Pix[y*src.Stride+x] = v
				}
			}
		}
	}
	original := append([]byte(nil), src.Pix...)
	dst := image.NewGray(image.Rect(0, 0, n, n))
	gift.Deblock(8, 8, 0, 0, float32(1)).Draw(dst, src, &gift.Options{Parallelization: false})

	edgeCoord := func(c int) bool {
		r := c % 8
		return r == 7 || r == 0
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			i := y*dst.Stride + x
			if dst.Pix[i] != original[i] && !edgeCoord(x) && !edgeCoord(y) {
				t.Fatalf("off-boundary pixel (%d,%d) changed without an adjacent edge", x, y)
			}
		}
	}
}

// Strong intra-block texture next to a boundary must be perturbed less than
// the flat-block artifact.
func TestDbkTextureProtected(t *testing.T) {
	flat := dbkTwoBlockGray(16, 8, 8, 100, 104)
	flatDst := image.NewGray(image.Rect(0, 0, 16, 8))
	gift.Deblock(8, 8, 0, 0, float32(1)).Draw(flatDst, flat, nil)
	flatMove := absDbkInt(int(flatDst.GrayAt(7, 0).Y) - 100)

	tex := image.NewGray(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			v := byte(96)
			if x%2 == 1 {
				v = 120
			}
			tex.Pix[y*tex.Stride+x] = v
		}
		for x := 8; x < 16; x++ {
			tex.Pix[y*tex.Stride+x] = 124
		}
	}
	texLeftOrig := tex.GrayAt(7, 0).Y
	texDst := image.NewGray(tex.Bounds())
	gift.Deblock(8, 8, 0, 0, float32(1)).Draw(texDst, tex, nil)
	texMove := absDbkInt(int(texDst.GrayAt(7, 0).Y) - int(texLeftOrig))

	if flatMove == 0 {
		t.Fatalf("flat case did not move")
	}
	if texMove >= flatMove {
		t.Fatalf("textured boundary moved %d, flat moved %d; texture not protected", texMove, flatMove)
	}
}

func absDbkInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Serial and parallel execution must produce byte-identical output across
// the specialized image types.
func TestDbkSerialParallelImageTypes(t *testing.T) {
	r := image.Rect(0, 0, 17, 13)
	ref := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ref.Set(x, y, color.NRGBA{
				R: uint8(13*x + 7*y),
				G: uint8(5*x + 11*y),
				B: uint8(17*x + 3*y),
				A: 255,
			})
		}
	}

	gray := image.NewGray(r)
	draw.Draw(gray, r, ref, r.Min, draw.Src)
	rgba := image.NewRGBA(r)
	draw.Draw(rgba, r, ref, r.Min, draw.Src)

	for name, src := range map[string]image.Image{"NRGBA": ref, "Gray": gray, "RGBA": rgba} {
		f := gift.Deblock(8, 8, 0, 0, float32(0.9))
		serial := image.NewNRGBA(f.Bounds(src.Bounds()))
		f.Draw(serial, src, &gift.Options{Parallelization: false})
		parallel := image.NewNRGBA(f.Bounds(src.Bounds()))
		f.Draw(parallel, src, &gift.Options{Parallelization: true})
		if !bytes.Equal(serial.Pix, parallel.Pix) {
			t.Fatalf("%s: serial/parallel mismatch", name)
		}
	}
}

// Output must be deterministic regardless of GOMAXPROCS.
func TestDbkParallelDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-3, -5, 20, 14))
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			i := src.PixOffset(x, y)
			src.Pix[i+0] = uint8(17*x + 31*y)
			src.Pix[i+1] = uint8(13*y + 7)
			src.Pix[i+2] = uint8(23*x + 5)
			src.Pix[i+3] = uint8(200)
		}
	}

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)

	var want []byte
	for _, procs := range []int{1, 2, 4, 8} {
		runtime.GOMAXPROCS(procs)
		dst := image.NewNRGBA(gift.Deblock(8, 8, 1, 1, float32(1)).Bounds(src.Bounds()))
		gift.Deblock(8, 8, 1, 1, float32(1)).Draw(dst, src, &gift.Options{Parallelization: true})
		if want == nil {
			want = append([]byte(nil), dst.Pix...)
			continue
		}
		if !bytes.Equal(dst.Pix, want) {
			t.Fatalf("non-deterministic output at GOMAXPROCS=%d", procs)
		}
	}
}

// Non-zero bounds must give the same relative result as a zero-origin image
// with identical relative pixels.
func TestDbkNonZeroBounds(t *testing.T) {
	w, h := 16, 16
	origin := image.NewGray(image.Rect(0, 0, w, h))
	shifted := image.NewGray(image.Rect(-4, -6, -4+w, -6+h))
	for ry := 0; ry < h; ry++ {
		for rx := 0; rx < w; rx++ {
			v := byte(80 + 4*rx + 3*ry)
			if rx >= 8 {
				v += 6
			}
			if ry >= 8 {
				v += 5
			}
			origin.Pix[ry*origin.Stride+rx] = v
			sx, sy := -4+rx, -6+ry
			shifted.Pix[shifted.PixOffset(sx, sy)] = v
		}
	}

	f := gift.Deblock(8, 8, 0, 0, float32(1))
	d0 := image.NewGray(f.Bounds(origin.Bounds()))
	f.Draw(d0, origin, nil)
	d1 := image.NewGray(f.Bounds(shifted.Bounds()))
	f.Draw(d1, shifted, nil)

	if !d1.Bounds().Eq(image.Rect(0, 0, w, h)) {
		t.Fatalf("unexpected shifted output bounds %v", d1.Bounds())
	}
	if !bytes.Equal(d0.Pix, d1.Pix) {
		t.Fatalf("non-zero bounds produced different relative output")
	}
}

// Transparent pixels must not produce halos or unstable output.
func TestDbkTransparentPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			i := src.PixOffset(x, y)
			switch {
			case x < 8:
				src.Pix[i+0], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 200, 30, 30, 255
			default:
				// Fully transparent with arbitrary RGB.
				src.Pix[i+0], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 11, 22, 33, 0
			}
		}
	}
	original := append([]byte(nil), src.Pix...)

	f := gift.Deblock(8, 8, 0, 0, float32(1))
	serial := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(serial, src, &gift.Options{Parallelization: false})
	parallel := image.NewNRGBA(f.Bounds(src.Bounds()))
	f.Draw(parallel, src, &gift.Options{Parallelization: true})

	if !bytes.Equal(serial.Pix, parallel.Pix) {
		t.Fatalf("serial/parallel mismatch on transparency")
	}
	if !bytes.Equal(src.Pix, original) {
		t.Fatalf("source modified")
	}
	// Fully transparent right block must be untouched (no invented alpha/RGB).
	for y := 0; y < 8; y++ {
		i := serial.PixOffset(8, y)
		if serial.Pix[i+3] != 0 {
			t.Fatalf("transparent pixel gained alpha at row %d: %v", y, serial.Pix[i:i+4])
		}
	}
}

// Degenerate narrow images must not panic and must preserve bounds.
func TestDbkNarrowImages(t *testing.T) {
	for _, w := range []int{1, 2, 3, 7, 8, 9, 17} {
		for _, h := range []int{1, 2, 3, 7, 8, 9, 17} {
			src := image.NewGray(image.Rect(0, 0, w, h))
			for i := range src.Pix {
				src.Pix[i] = uint8((i*17 + 40) & 0xff)
			}
			for _, phase := range []int{0, 1, 3} {
				f := gift.Deblock(w, h, phase, phase, float32(0.8))
				dst := image.NewGray(f.Bounds(src.Bounds()))
				f.Draw(dst, src, nil)
				if dst.Bounds().Dx() != w || dst.Bounds().Dy() != h {
					t.Fatalf("bounds changed for %dx%d phase%d", w, h, phase)
				}
				// Parallel path too.
				dst2 := image.NewGray(f.Bounds(src.Bounds()))
				f.Draw(dst2, src, &gift.Options{Parallelization: true})
				if !bytes.Equal(dst.Pix, dst2.Pix) {
					t.Fatalf("serial/parallel mismatch for %dx%d phase%d", w, h, phase)
				}
			}
		}
	}
}

// The flexible constructor forms must parse to equivalent filters.
func TestDbkConstructorFormsEquivalent(t *testing.T) {
	src := dbkTwoBlockGray(24, 16, 8, 100, 104)
	forms := []gift.Filter{
		gift.Deblock(8, 8, 0, 0, float32(1)),
		gift.Deblock(int(8), int(8), int(0), int(0), int(1)),
		gift.Deblock(8, 8, image.Pt(0, 0), float32(1)),
		gift.Deblock(8, 8, 0, float32(1)),
		gift.NewDeblock(gift.DeblockConfig{BlockWidth: 8, BlockHeight: 8, PhaseX: 0, PhaseY: 0, Strength: 1}),
	}
	var want []byte
	for i, f := range forms {
		dst := image.NewNRGBA(f.Bounds(src.Bounds()))
		f.Draw(dst, src, nil)
		if want == nil {
			want = append([]byte(nil), dst.Pix...)
			continue
		}
		if !bytes.Equal(dst.Pix, want) {
			t.Fatalf("constructor form %d produced different output", i)
		}
	}

	// Percentage strength 100 equals normalized full strength.
	s16 := dbkTwoBlockGray(16, 8, 8, 100, 104)
	a := image.NewGray(image.Rect(0, 0, 16, 8))
	b := image.NewGray(image.Rect(0, 0, 16, 8))
	gift.Deblock(8, 8, 0, 0, float32(1)).Draw(a, s16, nil)
	gift.Deblock(8, 8, 0, 0, float32(100)).Draw(b, s16, nil)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("percentage strength 100 differs from strength 1")
	}
}

// The exact call forms advertised in the documentation compile and behave.
func TestDbkReadmeForms(t *testing.T) {
	src := dbkTwoBlockGray(16, 8, 8, 100, 104)

	// Zero-strength literal forms must be identity.
	zeros := []gift.Filter{
		gift.Deblock(8, 8, 0, 0, 0),
		gift.Deblock(8, 8, 0, 0.0),
		gift.Deblock(8, 0.0),
		gift.Deblock(0.0),
	}
	for _, f := range zeros {
		dst := image.NewGray(image.Rect(0, 0, 16, 8))
		f.Draw(dst, src, nil)
		if !bytes.Equal(dst.Pix, src.Pix) {
			t.Fatalf("zero form not identity: %#v", f)
		}
	}

	// Advertised non-zero forms must shrink the boundary difference.
	nonZero := []gift.Filter{
		gift.Deblock(8, 8, 0, 0, 0.8),
		gift.Deblock(8, 8, image.Pt(0, 0), 0.8),
		gift.Deblock(8, 8, 0, 0.8),
		gift.Deblock(8, 8, 0.8),
		gift.Deblock(8, 0.8),
		gift.Deblock(0.8),
		gift.Deblock(gift.DeblockConfig{BlockWidth: 8, BlockHeight: 8, Strength: 0.8}),
	}
	for i, f := range nonZero {
		dst := image.NewGray(image.Rect(0, 0, 16, 8))
		f.Draw(dst, src, nil)
		d := absDbkInt(int(dst.GrayAt(8, 0).Y) - int(dst.GrayAt(7, 0).Y))
		if d >= 4 {
			t.Fatalf("form %d did not shrink boundary: diff=%d", i, d)
		}
	}
}

// The filter composes inside a GIFT chain without changing dimensions.
func TestDbkFilterChain(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range src.Pix {
		src.Pix[i] = uint8((i*13 + 5) & 0xff)
	}
	g := gift.New(
		gift.Deblock(8, 8, 0, 0, float32(0.8)),
		gift.Pixelate(2),
	)
	if !g.Bounds(src.Bounds()).Eq(src.Bounds()) {
		t.Fatalf("chain changed bounds: %v", g.Bounds(src.Bounds()))
	}
	dst := image.NewNRGBA(g.Bounds(src.Bounds()))
	g.Draw(dst, src)
	if len(dst.Pix) != len(src.Pix) {
		t.Fatalf("chain changed pixel count")
	}

	// Deblock then grayscale must run and keep size.
	g2 := gift.New(gift.Deblock(8, 8, 0, 0, float32(0.8)), gift.Grayscale())
	dst2 := image.NewGray(g2.Bounds(src.Bounds()))
	g2.Draw(dst2, src)
	if dst2.Bounds().Dx() != 16 || dst2.Bounds().Dy() != 16 {
		t.Fatalf("deblock+grayscale changed size")
	}
}
