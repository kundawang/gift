package gift_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/disintegration/gift"
)

type u140GenericImage struct {
	img image.Image
}

func (g u140GenericImage) ColorModel() color.Model { return g.img.ColorModel() }
func (g u140GenericImage) Bounds() image.Rectangle { return g.img.Bounds() }
func (g u140GenericImage) At(x, y int) color.Color { return g.img.At(x, y) }

func u140BuildRef() *image.NRGBA {
	r := image.Rect(0, 0, 13, 11)
	ref := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			a := uint8(255)
			if (x+2*y)%4 == 0 {
				a = 96
			}
			ref.SetNRGBA(x, y, color.NRGBA{
				R: uint8(19*x + 5),
				G: uint8(13*y + 11),
				B: uint8(7*x + 23),
				A: a,
			})
		}
	}
	return ref
}

func TestU140ImageTypesParallel(t *testing.T) {
	ref := u140BuildRef()
	r := ref.Bounds()

	rgba := image.NewRGBA(r)
	draw.Draw(rgba, r, ref, r.Min, draw.Src)

	nrgba64 := image.NewNRGBA64(r)
	draw.Draw(nrgba64, r, ref, r.Min, draw.Src)

	rgba64 := image.NewRGBA64(r)
	draw.Draw(rgba64, r, ref, r.Min, draw.Src)

	gray := image.NewGray(r)
	draw.Draw(gray, r, ref, r.Min, draw.Src)

	gray16 := image.NewGray16(r)
	draw.Draw(gray16, r, ref, r.Min, draw.Src)

	imgs := map[string]image.Image{
		"NRGBA":   ref,
		"RGBA":    rgba,
		"NRGBA64": nrgba64,
		"RGBA64":  rgba64,
		"Gray":    gray,
		"Gray16":  gray16,
		"generic": u140GenericImage{ref},
	}

	f := gift.ChromaticAberration(image.Pt(6, 5), 0.18, -0.22)
	for name, src := range imgs {
		var sPix, pPix []uint8
		var bounds image.Rectangle
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Errorf("%s: Draw panicked: %v", name, rec)
				}
			}()
			sdst := image.NewNRGBA64(f.Bounds(src.Bounds()))
			f.Draw(sdst, src, &gift.Options{Parallelization: false})
			pdst := image.NewNRGBA64(f.Bounds(src.Bounds()))
			f.Draw(pdst, src, &gift.Options{Parallelization: true})
			sPix, pPix, bounds = sdst.Pix, pdst.Pix, pdst.Bounds()
		}()
		if !bounds.Eq(image.Rect(0, 0, 13, 11)) {
			t.Errorf("%s: unexpected bounds %v", name, bounds)
		}
		if len(sPix) != len(pPix) {
			t.Errorf("%s: length mismatch", name)
			continue
		}
		for i := range sPix {
			if sPix[i] != pPix[i] {
				t.Errorf("%s: serial/parallel differ at byte %d: %d vs %d", name, i, sPix[i], pPix[i])
				break
			}
		}
	}
}

func TestU140ExtraArgShapes(t *testing.T) {
	src := u140BuildRef()
	ref := gift.ChromaticAberration(image.Pt(6, 5), 0.18, -0.22)
	refDst := image.NewNRGBA(ref.Bounds(src.Bounds()))
	ref.Draw(refDst, src, nil)

	// Coefficient pair array after an explicit center.
	f1 := gift.ChromaticAberration(image.Pt(6, 5), [2]float64{0.18, -0.22})
	d1 := image.NewNRGBA(f1.Bounds(src.Bounds()))
	f1.Draw(d1, src, nil)
	for i := range refDst.Pix {
		if d1.Pix[i] != refDst.Pix[i] {
			t.Fatalf("coeff pair shape differs at %d", i)
		}
	}

	// Optional trailing interpolation/integer/boolean arguments are ignored.
	f2 := gift.ChromaticAberration(image.Pt(6, 5), float32(0.18), float32(-0.22), gift.LinearInterpolation, true)
	d2 := image.NewNRGBA(f2.Bounds(src.Bounds()))
	f2.Draw(d2, src, nil)
	for i := range refDst.Pix {
		if d2.Pix[i] != refDst.Pix[i] {
			t.Fatalf("extra-arg shape differs at %d", i)
		}
	}
}
