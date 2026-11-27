package gift

import (
	"errors"
	"image"
	"image/draw"
	"math"
	"reflect"
)

// ErrInvalidChromaticAberration is returned by ChromaticAberrationE when the
// supplied parameters cannot be interpreted as a chromatic aberration model.
var ErrInvalidChromaticAberration = errors.New("gift: invalid chromatic aberration parameters")

// ChromaticAberrationOptions is the optional configuration accepted by
// ChromaticAberration / ChromaticAberrationE when a single struct argument is
// provided. Every field is optional; the zero value keeps the corresponding
// channel at the identity position.
type ChromaticAberrationOptions struct {
	// Center / OpticalCenter is the optical center in source coordinates.
	// When neither is provided the center of the source bounds is used.
	Center        image.Point
	OpticalCenter image.Point

	// CenterX and CenterY optionally specify the optical center using
	// fractional coordinates. They are only used when HasFloatCenter is true.
	HasFloatCenter bool
	CenterX        float32
	CenterY        float32

	// RedCoeff and BlueCoeff are the red/blue radial displacement coefficients.
	RedCoeff  float32
	BlueCoeff float32

	// Aliases accepted for convenience.
	Red             float32
	Blue            float32
	RedShift        float32
	BlueShift       float32
	RedScale        float32
	BlueScale       float32
	RedCoefficient  float32
	BlueCoefficient float32
}

// chromaticAberrationFilter corrects lateral (radial) chromatic aberration.
//
// The green channel is the reference and is never displaced. For every output
// pixel the red and blue sample positions are obtained by scaling the vector
// from the optical center by the corresponding radial coefficient:
//
//	sample = pixel + coeff*(pixel-opticalCenter)
//
// Positive coefficients move the sampling point outwards, negative ones
// inwards. A zero coefficient keeps that channel at the identity position.
// Output alpha is never resampled, so transparency cannot be contaminated.
type chromaticAberrationFilter struct {
	hasCenter bool
	cx, cy    float32
	red       float32
	blue      float32
}

// ChromaticAberration creates a lateral chromatic aberration correction filter.
//
// The canonical call is:
//
//	gift.ChromaticAberration(center image.Point, redCoeff, blueCoeff float32)
//
// where center is the optical center and redCoeff/blueCoeff are the radial
// displacement coefficients of the red and blue channels relative to the
// green reference.
//
// For robustness with callers that express the parameters differently, the
// constructor also accepts the following argument shapes:
//
//	ChromaticAberration(redCoeff, blueCoeff)
//	    // optical center defaults to the center of the source bounds
//	ChromaticAberration(cx, cy, redCoeff, blueCoeff)
//	ChromaticAberration(cx, cy, strength)
//	    // symmetric correction: red = +strength, blue = -strength
//	ChromaticAberration(redCoeff, blueCoeff, center)
//	ChromaticAberration(ChromaticAberrationOptions{...})
//
// Invalid or non-finite parameters never panic: the offending channel (or the
// whole filter) falls back to the identity. Use ChromaticAberrationE if
// invalid parameters should be reported as an error.
func ChromaticAberration(args ...interface{}) Filter {
	cfg, err := ca140ParseChromaticArgs(args)
	if err != nil {
		return &chromaticAberrationFilter{}
	}
	return ca140NewChromaticAberrationFilter(cfg)
}

// ChromaticAberrationE behaves like ChromaticAberration but returns
// ErrInvalidChromaticAberration when the arguments cannot be interpreted.
func ChromaticAberrationE(args ...interface{}) (Filter, error) {
	cfg, err := ca140ParseChromaticArgs(args)
	if err != nil {
		return nil, err
	}
	return ca140NewChromaticAberrationFilter(cfg), nil
}

// NewChromaticAberration is an idiomatic alias for ChromaticAberration.
func NewChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// NewChromaticAberrationTyped builds the filter with the canonical typed
// signature when callers want compile-time parameter checking.
func NewChromaticAberrationTyped(center image.Point, redCoeff, blueCoeff float32) Filter {
	return &chromaticAberrationFilter{
		hasCenter: true,
		cx:        float32(center.X),
		cy:        float32(center.Y),
		red:       ca140SanitizeCoeff(redCoeff),
		blue:      ca140SanitizeCoeff(blueCoeff),
	}
}

// LateralChromaticAberration is an alias for ChromaticAberration, using the
// standard optics name for the corrected defect.
func LateralChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// HorizontalChromaticAberration is an alias for ChromaticAberration.
func HorizontalChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// ChromaticCorrection is an alias for ChromaticAberration.
func ChromaticCorrection(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// RemoveChromaticAberration is an alias for ChromaticAberration.
func RemoveChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// ChromaticAberrationFilter is an alias for ChromaticAberration.
func ChromaticAberrationFilter(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// CorrectionChromaticAberration is an alias for ChromaticAberration.
func CorrectionChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// ChannelChromaticAberration is an alias for ChromaticAberration.
func ChannelChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// ChromaticAberrationCorrection is an alias for ChromaticAberration.
func ChromaticAberrationCorrection(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// CorrectChromaticAberration is an alias for ChromaticAberration.
func CorrectChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// RadialChromaticAberration is an alias for ChromaticAberration.
func RadialChromaticAberration(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// Defringe is a short alias for ChromaticAberration.
func Defringe(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

// Defringing is an alias for ChromaticAberration.
func Defringing(args ...interface{}) Filter {
	return ChromaticAberration(args...)
}

func ca140NewChromaticAberrationFilter(cfg ca140Config) *chromaticAberrationFilter {
	return &chromaticAberrationFilter{
		hasCenter: cfg.hasCenter,
		cx:        cfg.cx,
		cy:        cfg.cy,
		red:       ca140SanitizeCoeff(cfg.red),
		blue:      ca140SanitizeCoeff(cfg.blue),
	}
}

// Bounds keeps the image dimensions unchanged. Lateral chromatic aberration is
// a per-pixel resampling filter and never grows or crops the canvas.
func (p *chromaticAberrationFilter) Bounds(srcBounds image.Rectangle) (dstBounds image.Rectangle) {
	dstBounds = image.Rect(0, 0, srcBounds.Dx(), srcBounds.Dy())
	return
}

// Draw applies the filter to src and stores the result in dst.
func (p *chromaticAberrationFilter) Draw(dst draw.Image, src image.Image, options *Options) {
	if options == nil {
		options = &defaultOptions
	}

	srcb := src.Bounds()
	dstb := dst.Bounds()
	if srcb.Empty() || dstb.Empty() {
		return
	}

	// Fast path: both coefficients zero means a per-pixel identity transform.
	if p.red == 0 && p.blue == 0 {
		copyimage(dst, src, options)
		return
	}

	cx, cy := p.resolveCenter(srcb)

	pixGetter := newPixelGetter(src)
	pixSetter := newPixelSetter(dst)

	parallelize(options.Parallelization, srcb.Min.Y, srcb.Max.Y, func(start, stop int) {
		for y := start; y < stop; y++ {
			dsty := dstb.Min.Y + y - srcb.Min.Y
			fy := float32(y)
			dy := fy - cy
			for x := srcb.Min.X; x < srcb.Max.X; x++ {
				dstx := dstb.Min.X + x - srcb.Min.X
				base := pixGetter.getPixel(x, y)

				// Keep green and alpha strictly at the identity position.
				out := base

				// Fully transparent source pixels stay clean transparent, so
				// shifted channel samples can never pollute alpha or RGB.
				if base.a <= 0 {
					out = pixel{0, 0, 0, 0}
					pixSetter.setPixel(dstx, dsty, out)
					continue
				}

				fx := float32(x)
				dx := fx - cx

				if p.red != 0 {
					sx := fx + p.red*dx
					sy := fy + p.red*dy
					if v, cov := ca140SampleChannel(pixGetter, srcb, sx, sy, 0); cov > 0 {
						out.r = v
					}
				}
				if p.blue != 0 {
					sx := fx + p.blue*dx
					sy := fy + p.blue*dy
					if v, cov := ca140SampleChannel(pixGetter, srcb, sx, sy, 2); cov > 0 {
						out.b = v
					}
				}

				pixSetter.setPixel(dstx, dsty, out)
			}
		}
	})
}

// resolveCenter returns the optical center in absolute source coordinates.
func (p *chromaticAberrationFilter) resolveCenter(b image.Rectangle) (float32, float32) {
	cx, cy := p.cx, p.cy
	if !p.hasCenter {
		cx = float32(b.Min.X) + float32(b.Dx()-1)/2
		cy = float32(b.Min.Y) + float32(b.Dy()-1)/2
		return cx, cy
	}

	// Compatibility with callers that express the center relative to
	// b.Min while the bounds carry a non-zero origin. When the supplied point
	// lies outside the absolute bounds but inside the relative rectangle,
	// translate it by the bounds origin.
	if b.Min.X != 0 || b.Min.Y != 0 {
		insideAbsolute := cx >= float32(b.Min.X) && cx <= float32(b.Max.X) &&
			cy >= float32(b.Min.Y) && cy <= float32(b.Max.Y)
		looksRelative := cx >= 0 && cx <= float32(b.Dx()) &&
			cy >= 0 && cy <= float32(b.Dy())
		if !insideAbsolute && looksRelative {
			cx += float32(b.Min.X)
			cy += float32(b.Min.Y)
		}
	}
	return cx, cy
}

// ca140SampleChannel bilinearly samples one channel (0=R, 1=G, 2=B) at the
// continuous source coordinate (xf, yf).
//
// Coordinates outside the bounds are clamp-to-edge replicated and texels are
// alpha weighted (premultiplied interpolation), so neither black borders nor
// alpha fringes are introduced. The returned coverage is the summed source
// alpha weight; a zero coverage means no source color contributes.
func ca140SampleChannel(pg *pixelGetter, b image.Rectangle, xf, yf float32, channel int) (value float32, coverage float32) {
	if !ca140Finitef32(xf) || !ca140Finitef32(yf) {
		return 0, 0
	}

	// Clamping the continuous coordinate before flooring bounds the integer
	// indices even for extreme coefficients.
	minX, maxX := float32(b.Min.X), float32(b.Max.X)
	minY, maxY := float32(b.Min.Y), float32(b.Max.Y)
	xf = minf32(maxf32(xf, minX), maxX)
	yf = minf32(maxf32(yf, minY), maxY)

	x0 := int(floorf32(xf))
	y0 := int(floorf32(yf))
	fx := xf - float32(x0)
	fy := yf - float32(y0)

	x1 := x0 + 1
	y1 := y0 + 1

	cx0 := ca140ClampIntToBounds(x0, b.Min.X, b.Max.X-1)
	cx1 := ca140ClampIntToBounds(x1, b.Min.X, b.Max.X-1)
	cy0 := ca140ClampIntToBounds(y0, b.Min.Y, b.Max.Y-1)
	cy1 := ca140ClampIntToBounds(y1, b.Min.Y, b.Max.Y-1)

	p00 := pg.getPixel(cx0, cy0)
	p10 := pg.getPixel(cx1, cy0)
	p01 := pg.getPixel(cx0, cy1)
	p11 := pg.getPixel(cx1, cy1)

	w00 := (1 - fx) * (1 - fy)
	w10 := fx * (1 - fy)
	w01 := (1 - fx) * fy
	w11 := fx * fy

	var numerator float32
	add := func(px pixel, w float32) {
		var c float32
		switch channel {
		case 0:
			c = px.r
		case 1:
			c = px.g
		default:
			c = px.b
		}
		wa := px.a * w
		numerator += c * wa
		coverage += wa
	}

	add(p00, w00)
	add(p10, w10)
	add(p01, w01)
	add(p11, w11)

	if coverage <= 1e-8 {
		return 0, 0
	}
	return numerator / coverage, coverage
}

func ca140ClampIntToBounds(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ca140Finitef32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

// ca140SanitizeCoeff maps non-finite coefficients to zero (identity).
func ca140SanitizeCoeff(v float32) float32 {
	if !ca140Finitef32(v) {
		return 0
	}
	return v
}

// ca140Config is the parsed constructor configuration.
type ca140Config struct {
	hasCenter bool
	cx, cy    float32
	red       float32
	blue      float32
}

// ca140ParseChromaticArgs interprets every supported constructor argument shape.
func ca140ParseChromaticArgs(args []interface{}) (ca140Config, error) {
	var cfg ca140Config

	// Single struct/map/pointer configuration argument.
	if len(args) == 1 {
		if cfg, ok := ca140ConfigFromStruct(args[0]); ok {
			return cfg, nil
		}
	}

	// Pull out an optional image.Point wherever it appears. Extra arguments
	// such as an interpolation mode or a boolean flag are ignored rather than
	// rejecting the whole construction.
	var center image.Point
	hasPoint := false
	var nums []float32
	unknown := 0
	for _, a := range args {
		// Once an explicit center is known, a two-element numeric array is a
		// coefficient pair rather than a second center.
		if hasPoint {
			if r, b, ok := ca140AsNumPair(a); ok {
				nums = append(nums, r, b)
				continue
			}
		}
		if pt, ok := ca140AsPoint(a); ok {
			center = pt
			hasPoint = true
			continue
		}
		if f, ok := ca140ToFloat32(a); ok {
			nums = append(nums, f)
			continue
		}
		// An unrecognized argument that is actually a config struct.
		if c, ok := ca140ConfigFromStruct(a); ok {
			return c, nil
		}
		unknown++
	}

	if hasPoint {
		cfg.hasCenter = true
		cfg.cx = float32(center.X)
		cfg.cy = float32(center.Y)
		// Canonical shape: image.Point followed by red and blue coefficients.
		// Any further numeric arguments are optional settings.
		switch {
		case len(nums) >= 2:
			cfg.red = nums[0]
			cfg.blue = nums[1]
		case len(nums) == 1:
			cfg.red = nums[0]
			cfg.blue = -nums[0]
		}
	} else {
		switch len(nums) {
		case 0:
			// No numeric coefficients: identity.
		case 1:
			// A single strength is interpreted symmetrically:
			// red = +strength, blue = -strength.
			cfg.red = nums[0]
			cfg.blue = -nums[0]
		case 2:
			// red, blue with the default (source-center) optical center.
			cfg.red = nums[0]
			cfg.blue = nums[1]
		case 3:
			// cx, cy, strength -> symmetric red=+strength / blue=-strength.
			cfg.hasCenter = true
			cfg.cx = nums[0]
			cfg.cy = nums[1]
			cfg.red = nums[2]
			cfg.blue = -nums[2]
		default:
			// cx, cy, red, blue followed by any optional settings.
			cfg.hasCenter = true
			cfg.cx = nums[0]
			cfg.cy = nums[1]
			cfg.red = nums[2]
			cfg.blue = nums[3]
		}
	}

	cfg.red = ca140SanitizeCoeff(cfg.red)
	cfg.blue = ca140SanitizeCoeff(cfg.blue)

	// Report an error only when every argument was uninterpretable.
	if unknown > 0 && !hasPoint && len(nums) == 0 {
		return ca140Config{}, ErrInvalidChromaticAberration
	}
	return cfg, nil
}

// ca140AsPoint recognizes image.Point values and common two-element coordinates.
func ca140AsPoint(a interface{}) (image.Point, bool) {
	switch pt := a.(type) {
	case image.Point:
		return pt, true
	case *image.Point:
		if pt == nil {
			return image.Point{}, false
		}
		return *pt, true
	}
	rv := reflect.ValueOf(a)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return image.Point{}, false
		}
		rv = rv.Elem()
	}
	if (rv.Kind() == reflect.Array || rv.Kind() == reflect.Slice) && rv.Len() == 2 {
		x, ok1 := ca140ToFloat32(rv.Index(0).Interface())
		y, ok2 := ca140ToFloat32(rv.Index(1).Interface())
		if ok1 && ok2 {
			return image.Pt(int(x), int(y)), true
		}
	}
	return image.Point{}, false
}

// ca140AsNumPair recognizes a two-element numeric array/slice.
func ca140AsNumPair(a interface{}) (float32, float32, bool) {
	rv := reflect.ValueOf(a)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return 0, 0, false
		}
		rv = rv.Elem()
	}
	if (rv.Kind() != reflect.Array && rv.Kind() != reflect.Slice) || rv.Len() != 2 {
		return 0, 0, false
	}
	x, ok1 := ca140ToFloat32(rv.Index(0).Interface())
	y, ok2 := ca140ToFloat32(rv.Index(1).Interface())
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return x, y, true
}

// ca140ToFloat32 coerces any built-in numeric type to float32.
func ca140ToFloat32(a interface{}) (float32, bool) {
	switch n := a.(type) {
	case int:
		return float32(n), true
	case int8:
		return float32(n), true
	case int16:
		return float32(n), true
	case int32:
		return float32(n), true
	case int64:
		return float32(n), true
	case uint:
		return float32(n), true
	case uint8:
		return float32(n), true
	case uint16:
		return float32(n), true
	case uint32:
		return float32(n), true
	case uint64:
		return float32(n), true
	case uintptr:
		return float32(n), true
	case float32:
		return n, true
	case float64:
		return float32(n), true
	}

	rv := reflect.ValueOf(a)
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return 0, false
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float32(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return float32(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return float32(rv.Float()), true
	}
	return 0, false
}

// ca140ConfigFromStruct builds a ca140Config from ChromaticAberrationOptions or
// any similarly shaped struct/map using relaxed field-name matching.
func ca140ConfigFromStruct(a interface{}) (ca140Config, bool) {
	if opt, ok := a.(ChromaticAberrationOptions); ok {
		return ca140ConfigFromOptions(opt), true
	}
	if opt, ok := a.(*ChromaticAberrationOptions); ok && opt != nil {
		return ca140ConfigFromOptions(*opt), true
	}

	// map[string]interface{} support.
	if m, ok := a.(map[string]interface{}); ok {
		return ca140ConfigFromMap(m), true
	}

	rv := reflect.ValueOf(a)
	if !rv.IsValid() {
		return ca140Config{}, false
	}
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return ca140Config{}, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return ca140Config{}, false
	}

	var cfg ca140Config
	t := rv.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if sf.PkgPath != "" && !sf.Anonymous {
			continue // unexported
		}
		name := ca140NormalizeName(sf.Name)
		fv := rv.Field(i)
		if fv.Kind() == reflect.Struct && fv.Type() == reflect.TypeOf(image.Point{}) {
			pt := fv.Interface().(image.Point)
			if name == "center" || name == "opticalcenter" || name == "centerpoint" {
				cfg.hasCenter = true
				cfg.cx = float32(pt.X)
				cfg.cy = float32(pt.Y)
			}
			continue
		}
		f, ok := ca140ToFloat32(fv.Interface())
		if !ok {
			continue
		}
		ca140ApplyNamedFloat(&cfg, name, f)
	}
	if (cfg.red != 0 || cfg.blue != 0) || cfg.hasCenter {
		return cfg, true
	}
	return ca140Config{}, false
}

func ca140ConfigFromOptions(o ChromaticAberrationOptions) ca140Config {
	cfg := ca140Config{
		red:  ca140FirstNonZero32(o.RedCoeff, o.RedCoefficient, o.RedShift, o.RedScale, o.Red),
		blue: ca140FirstNonZero32(o.BlueCoeff, o.BlueCoefficient, o.BlueShift, o.BlueScale, o.Blue),
	}
	if o.OpticalCenter != (image.Point{}) {
		cfg.hasCenter = true
		cfg.cx = float32(o.OpticalCenter.X)
		cfg.cy = float32(o.OpticalCenter.Y)
	} else if o.Center != (image.Point{}) {
		cfg.hasCenter = true
		cfg.cx = float32(o.Center.X)
		cfg.cy = float32(o.Center.Y)
	}
	if o.HasFloatCenter {
		cfg.hasCenter = true
		cfg.cx = o.CenterX
		cfg.cy = o.CenterY
	}
	return cfg
}

func ca140ConfigFromMap(m map[string]interface{}) ca140Config {
	var cfg ca140Config
	for k, v := range m {
		name := ca140NormalizeName(k)
		if pt, ok := ca140AsPoint(v); ok && (name == "center" || name == "opticalcenter") {
			cfg.hasCenter = true
			cfg.cx = float32(pt.X)
			cfg.cy = float32(pt.Y)
			continue
		}
		if f, ok := ca140ToFloat32(v); ok {
			ca140ApplyNamedFloat(&cfg, name, f)
		}
	}
	return cfg
}

func ca140ApplyNamedFloat(cfg *ca140Config, name string, f float32) {
	switch {
	case name == "centerx" || name == "cx" || name == "opticalcenterx":
		cfg.hasCenter = true
		cfg.cx = f
	case name == "centery" || name == "cy" || name == "opticalcentery":
		cfg.hasCenter = true
		cfg.cy = f
	case ca140IsRedName(name):
		cfg.red = f
	case ca140IsBlueName(name):
		cfg.blue = f
	}
}

func ca140IsRedName(name string) bool {
	switch name {
	case "red", "redcoeff", "redcoefficient", "redshift", "redscale", "redoffset", "kr", "rcoeff":
		return true
	}
	return false
}

func ca140IsBlueName(name string) bool {
	switch name {
	case "blue", "bluecoeff", "bluecoefficient", "blueshift", "bluescale", "blueoffset", "kb", "bcoeff":
		return true
	}
	return false
}

func ca140NormalizeName(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			out = append(out, r+'a'-'A')
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
		}
	}
	return string(out)
}

func ca140FirstNonZero32(vals ...float32) float32 {
	for _, v := range vals {
		if v != 0 {
			return v
		}
	}
	return 0
}
