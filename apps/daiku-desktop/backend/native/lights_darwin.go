//go:build darwin

package native

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// Geometry structs as AppKit lays them out on 64-bit (CGFloat is float64).
type (
	cgPoint struct{ X, Y float64 }
	cgSize  struct{ Width, Height float64 }
	cgRect  struct {
		Origin cgPoint
		Size   cgSize
	}
)

var (
	selStdButton   = objc.RegisterName("standardWindowButton:")
	selSuperview   = objc.RegisterName("superview")
	selFrame       = objc.RegisterName("frame")
	selSetFrame    = objc.RegisterName("setFrame:")
	selSetFrameOrg = objc.RegisterName("setFrameOrigin:")

	selDefaultCenter = objc.RegisterName("defaultCenter")
	selAddObserver   = objc.RegisterName("addObserverForName:object:queue:usingBlock:")
	selStringUTF8    = objc.RegisterName("stringWithUTF8String:")
)

var (
	keepLightsOnce   sync.Once
	keepLightsBlocks []objc.Block // kept for the life of the process, never released
)

// NSWindowButton values: close, miniaturize, zoom.
var lightButtons = [3]int{0, 1, 2}

// InsetTrafficLights moves the window's three traffic light buttons so the
// close button sits at (x, y) from the top left, a port of tao's
// inset_traffic_lights (the code Tauri uses). It resizes the title bar
// container to the button height plus y, then places the buttons x apart by
// their default spacing. AppKit resets the buttons on resize and on leaving
// full screen, so call it again after those. It must run on the main thread.
// It does nothing when win is nil or a button is missing.
func InsetTrafficLights(win unsafe.Pointer, x, y float64) {
	if win == nil {
		return
	}
	w := objc.ID(uintptr(win))
	var btn [3]objc.ID
	for i, kind := range lightButtons {
		btn[i] = w.Send(selStdButton, kind)
		if btn[i] == 0 {
			return
		}
	}
	inner := btn[0].Send(selSuperview)
	if inner == 0 {
		return
	}
	container := inner.Send(selSuperview)
	if container == 0 {
		return
	}
	closeRect := objc.Send[cgRect](btn[0], selFrame)
	height := closeRect.Size.Height + y
	bar := objc.Send[cgRect](container, selFrame)
	bar.Size.Height = height
	bar.Origin.Y = objc.Send[cgRect](w, selFrame).Size.Height - height
	container.Send(selSetFrame, bar)

	spacing := objc.Send[cgRect](btn[1], selFrame).Origin.X - closeRect.Origin.X
	for i, b := range btn {
		origin := objc.Send[cgRect](b, selFrame).Origin
		origin.X = x + float64(i)*spacing
		b.Send(selSetFrameOrg, origin)
	}
}

// KeepTrafficLights insets the traffic lights now and again, synchronously,
// whenever AppKit resets them: on every resize and on leaving full screen. The
// observers run on the posting (main) thread inside the notification, so the
// buttons never show a reset frame, as with tao's windowDidResize. Only the
// first call has an effect. It must run on the main thread. It does nothing
// when win is nil.
func KeepTrafficLights(win unsafe.Pointer, x, y float64) {
	if win == nil {
		return
	}
	keepLightsOnce.Do(func() {
		InsetTrafficLights(win, x, y)
		w := objc.ID(uintptr(win))
		center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(selDefaultCenter)
		nsStr := objc.ID(objc.GetClass("NSString"))
		for _, name := range []string{
			"NSWindowDidResizeNotification",
			"NSWindowDidEndLiveResizeNotification",
			"NSWindowDidExitFullScreenNotification",
		} {
			blk := objc.NewBlock(func(objc.Block, objc.ID) {
				InsetTrafficLights(win, x, y)
			})
			keepLightsBlocks = append(keepLightsBlocks, blk)
			center.Send(selAddObserver, nsStr.Send(selStringUTF8, name), w, objc.ID(0), blk)
		}
	})
}
