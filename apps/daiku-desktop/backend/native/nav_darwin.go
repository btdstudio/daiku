//go:build darwin

package native

import (
	"errors"
	"net/url"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The IMP is a C callback with no closure, so the guard's two hooks live in
// package variables. They are set once, under navOnce, before the method is
// added to the delegate's class.
var (
	navOnce    sync.Once
	navAllow   func(*url.URL) bool
	navRefused func(string)
)

// WKNavigationActionPolicy values.
const (
	policyCancel = 0
	policyAllow  = 1
)

var (
	selContentView = objc.RegisterName("contentView")
	selSubviews    = objc.RegisterName("subviews")
	selCount       = objc.RegisterName("count")
	selObjectAt    = objc.RegisterName("objectAtIndex:")
	selIsKind      = objc.RegisterName("isKindOfClass:")
	selNavDelegate = objc.RegisterName("navigationDelegate")
	selSetNavDel   = objc.RegisterName("setNavigationDelegate:")
	selRequest     = objc.RegisterName("request")
	selTargetFrame = objc.RegisterName("targetFrame")
	selURL         = objc.RegisterName("URL")
	selAbsoluteStr = objc.RegisterName("absoluteString")
	selUTF8        = objc.RegisterName("UTF8String")
	selDecide      = objc.RegisterName("webView:decidePolicyForNavigationAction:decisionHandler:")
)

// InstallNavGuard adds a navigation policy to the web view in win (an
// NSWindow*). It finds the WKWebView under the content view and adds
// webView:decidePolicyForNavigationAction:decisionHandler: to its navigation
// delegate's class, then sets the delegate again so WebKit re-reads which
// selectors it answers. A navigation with no target frame (a new window), or
// one that allow refuses, is cancelled and reported to refused with its URL.
// It must run on the main thread, once. It returns an error when the web
// view or delegate is missing, or when the class already has the method.
func InstallNavGuard(win unsafe.Pointer, allow func(*url.URL) bool, refused func(string)) error {
	if win == nil {
		return errors.New("native: nil window")
	}
	if allow == nil {
		return errors.New("native: nil allow func")
	}
	web := findWebView(objc.ID(uintptr(win)).Send(selContentView), 0)
	if web == 0 {
		return errors.New("native: WKWebView not found")
	}
	delegate := web.Send(selNavDelegate)
	if delegate == 0 {
		return errors.New("native: web view has no navigation delegate")
	}
	navOnce.Do(func() {
		navAllow, navRefused = allow, refused
	})
	imp := objc.NewIMP(decidePolicy)
	if !delegate.Class().AddMethod(selDecide, imp, "v@:@@@?") {
		return errors.New("native: class_addMethod refused (delegate class already has a navigation policy)")
	}
	// WKWebView caches respondsToSelector: when the delegate is set.
	web.Send(selSetNavDel, delegate)
	return nil
}

// findWebView walks the subviews under v (depth at most 4) for a WKWebView.
func findWebView(v objc.ID, depth int) objc.ID {
	cls := objc.GetClass("WKWebView")
	if v == 0 || cls == 0 || depth > 4 {
		return 0
	}
	if objc.Send[bool](v, selIsKind, cls) {
		return v
	}
	subs := v.Send(selSubviews)
	if subs == 0 {
		return 0
	}
	n := objc.Send[uint](subs, selCount)
	for i := uint(0); i < n; i++ {
		if w := findWebView(subs.Send(selObjectAt, i), depth+1); w != 0 {
			return w
		}
	}
	return 0
}

// decidePolicy is the IMP for the delegate method. It always calls the
// decision handler exactly once: cancel on a refusal or a panic.
func decidePolicy(self objc.ID, _ objc.SEL, webView, action objc.ID, handler uintptr) {
	policy := uintptr(policyCancel)
	defer func() {
		if r := recover(); r != nil {
			policy = policyCancel
		}
		invokeBlock(handler, policy)
	}()
	raw := nsString(action.Send(selRequest).Send(selURL).Send(selAbsoluteStr))
	newWindow := action.Send(selTargetFrame) == 0
	var u *url.URL
	if parsed, err := url.Parse(raw); err == nil && raw != "" {
		u = parsed
	}
	if Decide(u, newWindow, navAllow) {
		policy = policyAllow
		return
	}
	if navRefused != nil {
		navRefused(raw)
	}
}

// invokeBlock calls a foreign block (the decision handler) with one argument.
// The invoke pointer is at offset 16 of the block literal on 64-bit; the block
// is the implicit first argument. objc.Block.Invoke only handles Go blocks.
func invokeBlock(block uintptr, arg uintptr) {
	if block == 0 {
		return
	}
	invoke := *(*uintptr)(ptr(block + 16))
	purego.SyscallN(invoke, block, arg)
}

// nsString copies an NSString's UTF-8 bytes into a Go string. A nil string
// gives "".
func nsString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[uintptr](s, selUTF8)
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(ptr(p + uintptr(n))) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr(p)), n))
}

// ptr turns an address owned by the Objective-C runtime into a pointer. Going
// through a variable's address keeps go vet's unsafeptr check quiet: the
// memory is not Go-managed, so the garbage collector never sees it.
func ptr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
