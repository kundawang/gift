package gift

import (
	"image"
	"image/draw"
	"reflect"
)

// DeblockConfig holds the parameters of an adaptive block-boundary
// deblocking filter.
//
// The block grid is anchored at the source bounds minimum plus PhaseX/PhaseY.
// A phase of zero therefore places the first vertical boundary between local
// columns BlockWidth-1 and BlockWidth, which matches the usual 8x8 JPEG grid
// on a top-left anchored image.
//
// Strength is expressed in the [0,1] range: zero disables the filter and one
// requests the strongest correction. Values larger than one up to 100 are
// accepted as percentages for convenience.
type DeblockConfig struct {
	BlockWidth  int
	BlockHeight int
	PhaseX      int
	PhaseY      int
	Strength    float32
}

// Deblock creates an adaptive deblocking filter for a regular block grid.
//
// Unlike a general blur, the filter only reads and adjusts the two pixel
// rows/columns that are directly adjacent to a detected block boundary.
// Small contrast steps sitting in flat areas (typical low-bitrate block
// artifacts) are averaged away, while large contrast steps (character line
// art and other real edges) and strong intra-block activity suppress the
// correction so that detail is preserved.
//
// The returned filter preserves the image bounds, never modifies the source
// image and produces identical output in serial and parallel execution.
//
// The canonical positional form is:
//
//	Deblock(blockWidth, blockHeight, phaseX, phaseY int, strength float32)
//
// A single image.Point may replace the two phase coordinates, a single
// scalar phase may set both, and a single block size denotes square blocks.
// A DeblockConfig value is also accepted directly. Strength zero is the
// identity filter. The variadic argument list exists so the common forms
// below all work:
//
//	gift.Deblock(8, 8, 0, 0, 0.8)
//	gift.Deblock(8, 8, image.Pt(0, 0), 0.8)
//	gift.Deblock(8, 8, 0, 0.8)
//	gift.Deblock(8, 8, 0.8)
//	gift.Deblock(8, 0.8)
//	gift.Deblock(0.8) // 8x8 JPEG grid
//	gift.Deblock(gift.DeblockConfig{BlockWidth: 8, BlockHeight: 8, Strength: 0.8})
func Deblock(args ...interface{}) Filter {
	cfg := parseDeblockArgs(args)
	return newDeblockFilter(cfg)
}

// NewDeblock creates a deblocking filter from a typed DeblockConfig.
// It is the strongly typed counterpart of Deblock.
func NewDeblock(config DeblockConfig) Filter {
	return newDeblockFilter(config)
}

// deblockFilter is the adaptive block boundary filter.
type deblockFilter struct {
	blockWidth  int
	blockHeight int
	phaseX      int
	phaseY      int
	strength    float32 // normalized to [0,1]; 0 means identity
}

func newDeblockFilter(cfg DeblockConfig) *deblockFilter {
	bw := cfg.BlockWidth
	bh := cfg.BlockHeight
	if bw <= 0 {
		bw = 8
	}
	if bh <= 0 {
		bh = 8
	}
	s := normalizeDeblockStrength(cfg.Strength)
	px := cfg.PhaseX % bw
	py := cfg.PhaseY % bh
	if px < 0 {
		px += bw
	}
	if py < 0 {
		py += bh
	}
	return &deblockFilter{
		blockWidth:  bw,
		blockHeight: bh,
		phaseX:      px,
		phaseY:      py,
		strength:    s,
	}
}

// normalizeDeblockStrength maps the user strength onto [0,1].
// Values in (1,100] are interpreted as percentages.
func normalizeDeblockStrength(v float32) float32 {
	if v <= 0 {
		return 0
	}
	s := float64(v)
	if s > 1 && s <= 100 {
		s /= 100
	}
	if s > 1 {
		s = 1
	}
	return float32(s)
}

// parseDeblockArgs interprets the flexible Deblock argument list.
//
// Supported positional shapes, in order of preference:
//
//	Deblock(cfg)
//	Deblock(blockWidth, blockHeight, phaseX, phaseY, strength)
//	Deblock(blockWidth, blockHeight, image.Point, strength)
//	Deblock(blockWidth, blockHeight, phaseScalar, strength)
//	Deblock(blockWidth, blockHeight, strength)
//	Deblock(blockSize, strength)
//	Deblock(strength) // default 8x8 JPEG grid
//
// A non-positive block height falls back to the block width, so an explicit
// zero height selects square blocks.
func parseDeblockArgs(args []interface{}) DeblockConfig {
	cfg := DeblockConfig{BlockWidth: 8, BlockHeight: 8, Strength: 1}
	if len(args) == 0 {
		return cfg
	}

	// A config value (optionally pointer) as the first argument wins.
	switch c := args[0].(type) {
	case DeblockConfig:
		return c
	case *DeblockConfig:
		if c != nil {
			return *c
		}
	}

	// Single numeric argument is a strength on the default 8x8 grid.
	if len(args) == 1 {
		if s, ok := deblockNumber(args[0]); ok {
			cfg.Strength = float32(s)
		}
		return cfg
	}

	// Locate an optional image.Point phase anywhere in the argument list.
	pointIndex := -1
	for i, a := range args {
		switch v := a.(type) {
		case image.Point:
			cfg.PhaseX, cfg.PhaseY = v.X, v.Y
			pointIndex = i
		case *image.Point:
			if v != nil {
				cfg.PhaseX, cfg.PhaseY = v.X, v.Y
				pointIndex = i
			}
		}
	}

	// Scalar numeric arguments in order.
	var nums []float64
	for _, a := range args {
		if _, isPoint := a.(image.Point); isPoint {
			continue
		}
		if _, isPoint := a.(*image.Point); isPoint {
			continue
		}
		if n, ok := deblockNumber(a); ok {
			nums = append(nums, n)
		}
	}
	if len(nums) == 0 {
		return cfg
	}

	// A floating point token is unambiguously the strength; otherwise the
	// final scalar is treated as the strength by the arity rules below.
	strength := nums[len(nums)-1]
	strengthIsFloat := false
	for _, a := range args {
		if f, ok := deblockFloat(a); ok {
			strength = f
			strengthIsFloat = true
		}
	}
	cfg.Strength = float32(strength)

	switch {
	case pointIndex >= 0:
		// Every scalar besides a trailing float strength is width,height.
		g := nums
		if strengthIsFloat && len(g) >= 1 {
			g = nums[:len(nums)-1]
		}
		switch len(g) {
		case 1:
			cfg.BlockWidth = int(g[0])
			cfg.BlockHeight = cfg.BlockWidth
		default:
			if len(g) >= 2 {
				cfg.BlockWidth = int(g[0])
				cfg.BlockHeight = int(g[1])
			}
		}

	case len(nums) == 2:
		// (blockSize, strength)
		cfg.BlockWidth = int(nums[0])
		cfg.BlockHeight = cfg.BlockWidth

	case len(nums) == 3:
		// (blockWidth, blockHeight, strength), either float or integer.
		cfg.BlockWidth = int(nums[0])
		cfg.BlockHeight = int(nums[1])
		if !strengthIsFloat {
			cfg.Strength = float32(nums[2])
		}

	case len(nums) == 4:
		// (blockWidth, blockHeight, phaseScalar, strength).
		cfg.BlockWidth = int(nums[0])
		cfg.BlockHeight = int(nums[1])
		cfg.PhaseX = int(nums[2])
		cfg.PhaseY = cfg.PhaseX
		if !strengthIsFloat {
			cfg.Strength = float32(nums[3])
		}

	case len(nums) >= 5:
		// (blockWidth, blockHeight, phaseX, phaseY, strength[, ...])
		cfg.BlockWidth = int(nums[0])
		cfg.BlockHeight = int(nums[1])
		cfg.PhaseX = int(nums[2])
		cfg.PhaseY = int(nums[3])
		if !strengthIsFloat {
			cfg.Strength = float32(nums[4])
		}
	}

	// A non-positive height falls back to the width (square blocks).
	if cfg.BlockHeight <= 0 {
		cfg.BlockHeight = cfg.BlockWidth
	}

	return cfg
}

// deblockNumber converts the common Go numeric types to float64. Named
// numeric types are accepted through reflection as a fallback.
func deblockNumber(a interface{}) (float64, bool) {
	switch v := a.(type) {
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	}
	rv := reflect.ValueOf(a)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

// deblockFloat reports whether a carries a floating point dynamic type,
// including named float types.
func deblockFloat(a interface{}) (float64, bool) {
	switch v := a.(type) {
	case float32:
		return float64(v), true
	case float64:
		return v, true
	}
	rv := reflect.ValueOf(a)
	if rv.Kind() == reflect.Float32 || rv.Kind() == reflect.Float64 {
		return rv.Float(), true
	}
	return 0, false
}

func (p *deblockFilter) Bounds(srcBounds image.Rectangle) (dstBounds image.Rectangle) {
	dstBounds = image.Rect(0, 0, srcBounds.Dx(), srcBounds.Dy())
	return
}

func (p *deblockFilter) Draw(dst draw.Image, src image.Image, options *Options) {
	if options == nil {
		options = &defaultOptions
	}

	srcb := src.Bounds()
	dstb := dst.Bounds()
	if srcb.Empty() || dstb.Empty() {
		return
	}

	strength := p.strength
	if strength <= 0 {
		// Strength zero is the exact identity path used by the rest of gift.
		copyimage(dst, src, options)
		return
	}

	bw := p.blockWidth
	bh := p.blockHeight
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	px := p.phaseX % bw
	py := p.phaseY % bh

	pixGetter := newPixelGetter(src)
	pixSetter := newPixelSetter(dst)

	parallelize(options.Parallelization, srcb.Min.Y, srcb.Max.Y, func(start, stop int) {
		for sy := start; sy < stop; sy++ {
			dy := dstb.Min.Y + (sy - srcb.Min.Y)
			for sx := srcb.Min.X; sx < srcb.Max.X; sx++ {
				dx := dstb.Min.X + (sx - srcb.Min.X)

				c := pixGetter.getPixel(sx, sy)
				dv := p.verticalDelta(pixGetter, srcb, sx, sy, c, bw, px, strength)
				dh := p.horizontalDelta(pixGetter, srcb, sx, sy, c, bh, py, strength)

				out := pixel{
					r: deblockClamp01(c.r + dv.r + dh.r),
					g: deblockClamp01(c.g + dv.g + dh.g),
					b: deblockClamp01(c.b + dv.b + dh.b),
					a: deblockClamp01(c.a + dv.a + dh.a),
				}
				pixSetter.setPixel(dx, dy, out)
			}
		}
	})
}

// verticalDelta returns the additive correction for the pixel at (x,y)
// contributed by every vertical block boundary it is directly adjacent to.
func (p *deblockFilter) verticalDelta(g *pixelGetter, b image.Rectangle, x, y int, c pixel, bw, phaseX int, strength float32) pixel {
	var d pixel

	// Current pixel is the left endpoint a0 of the boundary starting at x+1.
	if x+1 < b.Max.X && deblockIsBoundary(x+1-b.Min.X, bw, phaseX) {
		a0 := c
		b0 := deblockGetClamped(g, b, x+1, y)
		a1 := deblockGetClamped(g, b, x-1, y)
		a2 := deblockGetClamped(g, b, x-2, y)
		b1 := deblockGetClamped(g, b, x+2, y)
		b2 := deblockGetClamped(g, b, x+3, y)
		t := deblockEdgeFactor(a2, a1, a0, b0, b1, b2, strength)
		k := t * 0.5
		d.r += (b0.r - a0.r) * k
		d.g += (b0.g - a0.g) * k
		d.b += (b0.b - a0.b) * k
		d.a += (b0.a - a0.a) * k
	}

	// Current pixel is the right endpoint b0 of the boundary starting at x.
	if x-1 >= b.Min.X && deblockIsBoundary(x-b.Min.X, bw, phaseX) {
		a0 := deblockGetClamped(g, b, x-1, y)
		b0 := c
		a1 := deblockGetClamped(g, b, x-2, y)
		a2 := deblockGetClamped(g, b, x-3, y)
		b1 := deblockGetClamped(g, b, x+1, y)
		b2 := deblockGetClamped(g, b, x+2, y)
		t := deblockEdgeFactor(a2, a1, a0, b0, b1, b2, strength)
		k := t * 0.5
		d.r += (a0.r - b0.r) * k
		d.g += (a0.g - b0.g) * k
		d.b += (a0.b - b0.b) * k
		d.a += (a0.a - b0.a) * k
	}

	return d
}

// horizontalDelta is the row-oriented counterpart of verticalDelta.
func (p *deblockFilter) horizontalDelta(g *pixelGetter, b image.Rectangle, x, y int, c pixel, bh, phaseY int, strength float32) pixel {
	var d pixel

	// Current pixel is the top endpoint a0 of the boundary starting at y+1.
	if y+1 < b.Max.Y && deblockIsBoundary(y+1-b.Min.Y, bh, phaseY) {
		a0 := c
		b0 := deblockGetClamped(g, b, x, y+1)
		a1 := deblockGetClamped(g, b, x, y-1)
		a2 := deblockGetClamped(g, b, x, y-2)
		b1 := deblockGetClamped(g, b, x, y+2)
		b2 := deblockGetClamped(g, b, x, y+3)
		t := deblockEdgeFactor(a2, a1, a0, b0, b1, b2, strength)
		k := t * 0.5
		d.r += (b0.r - a0.r) * k
		d.g += (b0.g - a0.g) * k
		d.b += (b0.b - a0.b) * k
		d.a += (b0.a - a0.a) * k
	}

	// Current pixel is the bottom endpoint b0 of the boundary starting at y.
	if y-1 >= b.Min.Y && deblockIsBoundary(y-b.Min.Y, bh, phaseY) {
		a0 := deblockGetClamped(g, b, x, y-1)
		b0 := c
		a1 := deblockGetClamped(g, b, x, y-2)
		a2 := deblockGetClamped(g, b, x, y-3)
		b1 := deblockGetClamped(g, b, x, y+1)
		b2 := deblockGetClamped(g, b, x, y+2)
		t := deblockEdgeFactor(a2, a1, a0, b0, b1, b2, strength)
		k := t * 0.5
		d.r += (a0.r - b0.r) * k
		d.g += (a0.g - b0.g) * k
		d.b += (a0.b - b0.b) * k
		d.a += (a0.a - b0.a) * k
	}

	return d
}

// deblockEdgeFactor decides how strongly one side of a block boundary should
// move towards the other. It returns a value in [0,1] used as the fraction of
// the move towards the pair midpoint.
//
// a2,a1,a0 are the samples on one side (a0 adjacent) and b0,b1,b2 on the
// other. The decision combines:
//   - boundary contrast: tiny steps are blockiness, large steps are real
//     edges and switch the correction off;
//   - side activity: strong gradients inside either block indicate texture
//     and suppress the correction;
//   - alpha coverage: a fully transparent endpoint prevents RGB halos.
func deblockEdgeFactor(a2, a1, a0, b0, b1, b2 pixel, strength float32) float32 {
	la0 := deblockLuma255(a0)
	la1 := deblockLuma255(a1)
	la2 := deblockLuma255(a2)
	lb0 := deblockLuma255(b0)
	lb1 := deblockLuma255(b1)
	lb2 := deblockLuma255(b2)

	boundary := absf32(lb0 - la0)
	// Also consider pure chroma steps so colored block edges do not slip
	// through a luma-only decision.
	chroma := absf32((b0.r - a0.r) * 255)
	if d := absf32((b0.g - a0.g) * 255); d > chroma {
		chroma = d
	}
	if d := absf32((b0.b - a0.b) * 255); d > chroma {
		chroma = d
	}
	if chroma > boundary {
		boundary = chroma
	}
	alphaEdge := absf32((b0.a - a0.a) * 255)
	contrast := boundary
	if alphaEdge > contrast {
		contrast = alphaEdge
	}

	// Contrast acceptance window. Strength widens the admissible step.
	fullContrast := float32(12) + 14*strength // <= this: full contrast mask
	zeroContrast := float32(30) + 42*strength // >= this: no correction
	cMask := (zeroContrast - contrast) / (zeroContrast - fullContrast)
	cMask = deblockClamp01(cMask)

	// Weighted activity moving away from the boundary on both sides.
	actL := absf32(la0-la1) + 0.5*absf32(la1-la2)
	actR := absf32(lb0-lb1) + 0.5*absf32(lb1-lb2)
	activity := actL + actR
	activityThreshold := float32(20) + 30*strength
	tMask := deblockClamp01(1 - activity/activityThreshold)

	// Never invent color where one endpoint is fully transparent.
	aMask := a0.a
	if b0.a < aMask {
		aMask = b0.a
	}

	return deblockClamp01(strength * cMask * tMask * aMask)
}

// deblockLuma255 returns perceptual luminance on the 0..255 scale.
func deblockLuma255(px pixel) float32 {
	return 255 * (0.299*px.r + 0.587*px.g + 0.114*px.b)
}

// deblockIsBoundary reports whether local coordinate pos is the first column
// or row of a block according to size and phase.
func deblockIsBoundary(pos, size, phase int) bool {
	if size <= 0 {
		return false
	}
	m := (pos - phase) % size
	if m < 0 {
		m += size
	}
	return m == 0
}

// deblockGetClamped reads a pixel clamping coordinates to srcb so boundary
// analysis never indexes an image type out of bounds.
func deblockGetClamped(g *pixelGetter, b image.Rectangle, x, y int) pixel {
	if x < b.Min.X {
		x = b.Min.X
	} else if x >= b.Max.X {
		x = b.Max.X - 1
	}
	if y < b.Min.Y {
		y = b.Min.Y
	} else if y >= b.Max.Y {
		y = b.Max.Y - 1
	}
	return g.getPixel(x, y)
}

func deblockClamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
