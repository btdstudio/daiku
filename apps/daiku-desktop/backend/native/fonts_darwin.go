//go:build darwin

package native

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The CoreText lookup, through purego with no cgo (spike: macos-native.md
// section 3). The faces are the font files CoreText reports for the exact
// family name, so fonts in ~/Library/Fonts and Font Book are seen too.

const (
	kCFStringEncodingUTF8 = 0x08000100
	kCFNumberSInt64Type   = 4

	symbolicItalic = 1 << 0
	symbolicBold   = 1 << 1
)

// The CoreFoundation and CoreText calls. Every CF object is a uintptr.
var (
	cfStringCreateWithCString func(alloc uintptr, s string, enc uint32) uintptr
	cfDictionaryCreate        func(alloc uintptr, keys, values *uintptr, n int, keyCB, valCB uintptr) uintptr
	cfSetCreate               func(alloc uintptr, values *uintptr, n int, cb uintptr) uintptr
	cfArrayGetCount           func(arr uintptr) int
	cfArrayGetValueAtIndex    func(arr uintptr, i int) uintptr
	cfDictionaryGetValue      func(dict, key uintptr) uintptr
	cfNumberGetValue          func(num uintptr, kind int, out *int64) bool
	cfURLGetFSRepresentation  func(url uintptr, resolveAgainstBase bool, buf *byte, maxLen int) bool
	cfGetTypeID               func(obj uintptr) uintptr
	cfURLGetTypeID            func() uintptr
	cfDictionaryGetTypeID     func() uintptr
	cfNumberGetTypeID         func() uintptr
	cfRelease                 func(obj uintptr)

	ctDescriptorCreate   func(attrs uintptr) uintptr
	ctDescriptorMatching func(desc, mandatory uintptr) uintptr
	ctDescriptorCopyAttr func(desc, attr uintptr) uintptr

	// The values of the kCT* keys (dereferenced) and the addresses of the callbacks.
	keyFamily, keyURL, keyTraits, keySymbolic uintptr
	dictKeyCB, dictValueCB, setCB             uintptr

	ctOnce  sync.Once
	ctReady bool
)

func init() {
	lister = coreTextFaces
}

// deref reads the pointer-sized value at a symbol's address.
func deref(addr uintptr) uintptr {
	p := unsafe.Pointer(&addr)
	return *(*uintptr)(*(*unsafe.Pointer)(p))
}

// loadCoreText opens the two frameworks once. It reports whether every symbol
// was found.
func loadCoreText() (ok bool) {
	ctOnce.Do(func() {
		defer func() {
			if recover() != nil {
				ctReady = false
			}
		}()
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		ct, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfDictionaryCreate, cf, "CFDictionaryCreate")
		purego.RegisterLibFunc(&cfSetCreate, cf, "CFSetCreate")
		purego.RegisterLibFunc(&cfArrayGetCount, cf, "CFArrayGetCount")
		purego.RegisterLibFunc(&cfArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cfDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&cfNumberGetValue, cf, "CFNumberGetValue")
		purego.RegisterLibFunc(&cfURLGetFSRepresentation, cf, "CFURLGetFileSystemRepresentation")
		purego.RegisterLibFunc(&cfGetTypeID, cf, "CFGetTypeID")
		purego.RegisterLibFunc(&cfURLGetTypeID, cf, "CFURLGetTypeID")
		purego.RegisterLibFunc(&cfDictionaryGetTypeID, cf, "CFDictionaryGetTypeID")
		purego.RegisterLibFunc(&cfNumberGetTypeID, cf, "CFNumberGetTypeID")
		purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&ctDescriptorCreate, ct, "CTFontDescriptorCreateWithAttributes")
		purego.RegisterLibFunc(&ctDescriptorMatching, ct, "CTFontDescriptorCreateMatchingFontDescriptors")
		purego.RegisterLibFunc(&ctDescriptorCopyAttr, ct, "CTFontDescriptorCopyAttribute")

		sym := func(lib uintptr, name string) uintptr {
			a, err := purego.Dlsym(lib, name)
			if err != nil || a == 0 {
				panic(name)
			}
			return a
		}
		keyFamily = deref(sym(ct, "kCTFontFamilyNameAttribute"))
		keyURL = deref(sym(ct, "kCTFontURLAttribute"))
		keyTraits = deref(sym(ct, "kCTFontTraitsAttribute"))
		keySymbolic = deref(sym(ct, "kCTFontSymbolicTrait"))
		dictKeyCB = sym(cf, "kCFTypeDictionaryKeyCallBacks")
		dictValueCB = sym(cf, "kCFTypeDictionaryValueCallBacks")
		setCB = sym(cf, "kCFTypeSetCallBacks")
		ctReady = keyFamily != 0 && keyURL != 0 && keyTraits != 0 && keySymbolic != 0
	})
	return ctReady
}

// coreTextFaces asks CoreText for the files of family, in its order. It finds
// nothing when the frameworks can't be loaded.
func coreTextFaces(family string) []found {
	if !loadCoreText() {
		return nil
	}
	name := cfStringCreateWithCString(0, family, kCFStringEncodingUTF8)
	if name == 0 {
		return nil
	}
	defer cfRelease(name)

	keys, values := []uintptr{keyFamily}, []uintptr{name}
	attrs := cfDictionaryCreate(0, &keys[0], &values[0], 1, dictKeyCB, dictValueCB)
	if attrs == 0 {
		return nil
	}
	defer cfRelease(attrs)
	desc := ctDescriptorCreate(attrs)
	if desc == 0 {
		return nil
	}
	defer cfRelease(desc)

	// The family is mandatory, so other families don't match loosely.
	mandatory := cfSetCreate(0, &keys[0], 1, setCB)
	if mandatory == 0 {
		return nil
	}
	defer cfRelease(mandatory)
	matches := ctDescriptorMatching(desc, mandatory)
	if matches == 0 {
		return nil
	}
	defer cfRelease(matches)

	var out []found
	for i, n := 0, cfArrayGetCount(matches); i < n; i++ {
		item := cfArrayGetValueAtIndex(matches, i) // not owned
		if item == 0 {
			continue
		}
		path, ok := descriptorPath(item)
		if !ok {
			continue
		}
		sym := descriptorSymbolic(item)
		out = append(out, found{path: path, bold: sym&symbolicBold != 0, italic: sym&symbolicItalic != 0})
	}
	return out
}

// descriptorPath is the file path of a descriptor's URL attribute, when it is
// a CFURL with one.
func descriptorPath(item uintptr) (string, bool) {
	url := ctDescriptorCopyAttr(item, keyURL)
	if url == 0 {
		return "", false
	}
	defer cfRelease(url)
	if cfGetTypeID(url) != cfURLGetTypeID() {
		return "", false
	}
	buf := make([]byte, 4096)
	if !cfURLGetFSRepresentation(url, true, &buf[0], len(buf)) {
		return "", false
	}
	end := 0
	for end < len(buf) && buf[end] != 0 {
		end++
	}
	if end == 0 {
		return "", false
	}
	return string(buf[:end]), true
}

// descriptorSymbolic is the symbolic trait of a descriptor, or 0 when it has
// no traits dictionary holding a number.
func descriptorSymbolic(item uintptr) int64 {
	traits := ctDescriptorCopyAttr(item, keyTraits)
	if traits == 0 {
		return 0
	}
	defer cfRelease(traits)
	if cfGetTypeID(traits) != cfDictionaryGetTypeID() {
		return 0
	}
	num := cfDictionaryGetValue(traits, keySymbolic) // not owned
	if num == 0 || cfGetTypeID(num) != cfNumberGetTypeID() {
		return 0
	}
	var v int64
	if !cfNumberGetValue(num, kCFNumberSInt64Type, &v) {
		return 0
	}
	return v
}
