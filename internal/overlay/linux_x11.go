//go:build linux

package overlay

/*
#cgo pkg-config: x11 xext xtst xfixes xrandr gtk+-3.0 gdk-3.0
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <X11/Xutil.h>
#include <X11/keysym.h>
#include <X11/extensions/XTest.h>
#include <X11/extensions/shape.h>
#include <X11/extensions/Xfixes.h>
#include <X11/extensions/Xrandr.h>
#include <gtk/gtk.h>
#include <gdk/gdkx.h>

static int mrw_xerror(Display *d, XErrorEvent *e) { (void)d; (void)e; return 0; }

static void mrw_init_threads(void) {
    XInitThreads();
}

static Display *mrw_open(void) {
    Display *d = XOpenDisplay(NULL);
    if (d) XSetErrorHandler(mrw_xerror);
    return d;
}

static int mrw_pointer(Display *d, int *x, int *y, unsigned int *mask) {
    Window root = DefaultRootWindow(d), r1, child;
    int rx = 0, ry = 0, wx = 0, wy = 0;
    unsigned int m = 0;
    if (!XQueryPointer(d, root, &r1, &child, &rx, &ry, &wx, &wy, &m)) return 0;
    if (x) *x = rx;
    if (y) *y = ry;
    if (mask) *mask = m;
    return 1;
}

static int mrw_button_down(Display *d, int button) {
    int x = 0, y = 0;
    unsigned int m = 0;
    if (!mrw_pointer(d, &x, &y, &m)) return 0;
    switch (button) {
    case 1: return (m & Button1Mask) != 0;
    case 2: return (m & Button2Mask) != 0;
    case 3: return (m & Button3Mask) != 0;
    }
    return 0;
}

static int mrw_key_down(Display *d, KeySym ks) {
    KeyCode kc = XKeysymToKeycode(d, ks);
    if (!kc) return 0;
    char keys[32];
    XQueryKeymap(d, keys);
    return (keys[kc / 8] & (1 << (kc % 8))) != 0;
}

static int mrw_fake_key(Display *d, KeySym ks, int press) {
    KeyCode kc = XKeysymToKeycode(d, ks);
    if (!kc) return 0;
    XTestFakeKeyEvent(d, kc, press ? True : False, CurrentTime);
    XFlush(d);
    return 1;
}

static int mrw_move_pointer(Display *d, int x, int y) {
    if (!XTestFakeMotionEvent(d, -1, x, y, CurrentTime)) return 0;
    XFlush(d);
    return 1;
}

// GTK makes a non-resizable window's current size its min and max hints;
// under a compositor that then rejects our own resize.
static void mrw_set_resizable(GtkWidget *w, int on) {
    if (w && GTK_IS_WINDOW(w)) gtk_window_set_resizable(GTK_WINDOW(w), on ? TRUE : FALSE);
}

// Set per-window WM_CLASS/_NET_WM_NAME/_GTK_APPLICATION_ID and input shape
// through GDK on the GTK connection. The main thread must not wait on the
// overlay's separate X11 worker from inside a GTK callback.
static void mrw_gdk_set_class_title(void *widget, const char *cls, const char *title) {
    GtkWidget *w = (GtkWidget *)widget;
    if (!w || !gtk_widget_get_realized(w)) return;
    GdkWindow *gw = gtk_widget_get_window(w);
    if (!gw) return;
    if (cls && *cls) {
        gsize len = strlen(cls);
        guchar *data = g_malloc(len * 2 + 2);
        memcpy(data, cls, len + 1);
        memcpy(data + len + 1, cls, len + 1);
        gdk_property_change(gw, gdk_atom_intern("WM_CLASS", FALSE), gdk_atom_intern("STRING", FALSE), 8, GDK_PROP_MODE_REPLACE, data, (gint)(len * 2 + 2));
        g_free(data);
        gdk_property_change(gw, gdk_atom_intern("_GTK_APPLICATION_ID", FALSE), gdk_atom_intern("UTF8_STRING", FALSE), 8, GDK_PROP_MODE_REPLACE, (const guchar *)cls, (gint)len);
    }
    if (title && *title) {
        gdk_window_set_title(gw, title);
        gdk_property_change(gw, gdk_atom_intern("_NET_WM_NAME", FALSE), gdk_atom_intern("UTF8_STRING", FALSE), 8, GDK_PROP_MODE_REPLACE, (const guchar *)title, (gint)strlen(title));
    }
}

static void mrw_gdk_set_click_through(void *widget, int on) {
    GtkWidget *w = (GtkWidget *)widget;
    if (!w || !gtk_widget_get_realized(w)) return;
    GdkWindow *gw = gtk_widget_get_window(w);
    if (!gw) return;
    cairo_region_t *region = on ? cairo_region_create() : NULL;
    gdk_window_input_shape_combine_region(gw, region, 0, 0);
    if (region) cairo_region_destroy(region);
}

typedef struct {
    char name[64];
    int x, y, w, h;
} MrwXMon;

static int mrw_monitors(Display *d, MrwXMon *out, int max) {
    int n = 0;
    XRRMonitorInfo *mons = XRRGetMonitors(d, DefaultRootWindow(d), True, &n);
    if (!mons) return 0;
    int count = 0;
    for (int i = 0; i < n && count < max; i++) {
        out[count].x = mons[i].x;
        out[count].y = mons[i].y;
        out[count].w = mons[i].width;
        out[count].h = mons[i].height;
        char *name = XGetAtomName(d, mons[i].name);
        if (name) {
            snprintf(out[count].name, sizeof(out[count].name), "%s", name);
            XFree(name);
        } else {
            out[count].name[0] = 0;
        }
        count++;
    }
    XRRFreeMonitors(mons);
    return count;
}

static unsigned long mrw_active_window(Display *d) {
    Window root = DefaultRootWindow(d);
    Atom a = XInternAtom(d, "_NET_ACTIVE_WINDOW", False);
    Atom type;
    int fmt;
    unsigned long n = 0, after = 0;
    unsigned char *data = NULL;
    if (XGetWindowProperty(d, root, a, 0, 1, False, AnyPropertyType, &type, &fmt, &n, &after, &data) != Success) return 0;
    unsigned long w = 0;
    if (data && n >= 1 && fmt == 32) w = (unsigned long)(*(long *)data);
    if (data) XFree(data);
    return w;
}

static unsigned long mrw_cardinal(Display *d, Window w, const char *prop) {
    Atom a = XInternAtom(d, prop, False), type;
    int fmt;
    unsigned long n = 0, after = 0;
    unsigned char *data = NULL;
    if (XGetWindowProperty(d, w, a, 0, 1, False, AnyPropertyType, &type, &fmt, &n, &after, &data) != Success) return 0;
    unsigned long v = 0;
    if (data && n >= 1 && fmt == 32) v = (unsigned long)(*(long *)data);
    if (data) XFree(data);
    return v;
}

static int mrw_text_prop(Display *d, Window w, const char *prop, char *out, int max) {
    if (max <= 0) return 0;
    out[0] = 0;
    Atom a = XInternAtom(d, prop, False), type;
    int fmt;
    unsigned long n = 0, after = 0;
    unsigned char *data = NULL;
    if (XGetWindowProperty(d, w, a, 0, 1024, False, AnyPropertyType, &type, &fmt, &n, &after, &data) != Success) return 0;
    int len = 0;
    if (data && fmt == 8 && n > 0) {
        len = (int)n;
        if (len > max - 1) len = max - 1;
        memcpy(out, data, len);
        out[len] = 0;
    }
    if (data) XFree(data);
    return len;
}

static int mrw_window_list(Display *d, Window **out) {
    *out = NULL;
    Atom a = XInternAtom(d, "_NET_CLIENT_LIST", False), type;
    int fmt;
    unsigned long n = 0, after = 0;
    unsigned char *data = NULL;
    if (XGetWindowProperty(d, DefaultRootWindow(d), a, 0, 8192, False, AnyPropertyType, &type, &fmt, &n, &after, &data) == Success && data && n > 0 && fmt == 32) {
        Window *arr = (Window *)malloc(sizeof(Window) * n);
        if (!arr) { XFree(data); return 0; }
        long *src = (long *)data;
        for (unsigned long i = 0; i < n; i++) arr[i] = (Window)src[i];
        XFree(data);
        *out = arr;
        return (int)n;
    }
    if (data) XFree(data);
    Window r, parent, *children = NULL;
    unsigned int nc = 0;
    if (!XQueryTree(d, DefaultRootWindow(d), &r, &parent, &children, &nc)) return 0;
    Window *arr = (Window *)malloc(sizeof(Window) * (nc ? nc : 1));
    if (!arr) { if (children) XFree(children); return 0; }
    for (unsigned int i = 0; i < nc; i++) arr[i] = children[i];
    if (children) XFree(children);
    *out = arr;
    return (int)nc;
}

static int mrw_geometry(Display *d, Window w, int *x, int *y, int *wd, int *ht, int *mapped) {
    XWindowAttributes a;
    if (!XGetWindowAttributes(d, w, &a)) return 0;
    Window child;
    int ax = 0, ay = 0;
    if (!XTranslateCoordinates(d, w, DefaultRootWindow(d), 0, 0, &ax, &ay, &child)) {
        ax = a.x;
        ay = a.y;
    }
    if (x) *x = ax;
    if (y) *y = ay;
    if (wd) *wd = a.width;
    if (ht) *ht = a.height;
    if (mapped) *mapped = (a.map_state == IsViewable);
    return 1;
}

static void mrw_clear_size_hints(Display *d, Window w) {
    XSizeHints hints;
    long supplied = 0;
    if (XGetWMNormalHints(d, w, &hints, &supplied)) {
        hints.flags &= ~(PMinSize | PMaxSize | PResizeInc | PAspect);
        XSetWMNormalHints(d, w, &hints);
    }
}

static int mrw_move_resize(Display *d, Window w, int x, int y, int wd, int ht) {
    // Wails marks its frameless windows non-resizable; GTK then advertises
    // their size as both minimum and maximum, and the compositor refuses any
    // other size. The app places and sizes these windows itself.
    mrw_clear_size_hints(d, w);
    XMoveResizeWindow(d, w, x, y, wd > 0 ? wd : 1, ht > 0 ? ht : 1);
    XSync(d, False);
    return 1;
}

static int mrw_move_window(Display *d, Window w, int x, int y) {
    XMoveWindow(d, w, x, y);
    XSync(d, False);
    return 1;
}

static int mrw_map_raised(Display *d, Window w) {
    mrw_clear_size_hints(d, w);
    XMapRaised(d, w);
    XSync(d, False);
    return 1;
}

static int mrw_raise(Display *d, Window w) {
    XRaiseWindow(d, w);
    XFlush(d);
    return 1;
}

static int mrw_visible(Display *d, Window w) {
    XWindowAttributes a;
    if (!XGetWindowAttributes(d, w, &a)) return 0;
    return a.map_state == IsViewable;
}

static int mrw_set_class_title(Display *d, Window w, const char *cls, const char *title) {
    if (cls && *cls) {
        XClassHint hint;
        hint.res_name = (char *)cls;
        hint.res_class = (char *)cls;
        XSetClassHint(d, w, &hint);
        XChangeProperty(d, w, XInternAtom(d, "_GTK_APPLICATION_ID", False), XInternAtom(d, "UTF8_STRING", False), 8, PropModeReplace, (const unsigned char *)cls, (int)strlen(cls));
    }
    if (title && *title) {
        XChangeProperty(d, w, XInternAtom(d, "_NET_WM_NAME", False), XInternAtom(d, "UTF8_STRING", False), 8, PropModeReplace, (const unsigned char *)title, (int)strlen(title));
        XChangeProperty(d, w, XA_WM_NAME, XA_STRING, 8, PropModeReplace, (const unsigned char *)title, (int)strlen(title));
    }
    XSync(d, False);
    return 1;
}

static int mrw_set_click_through(Display *d, Window w, int on) {
    if (on) {
        XserverRegion region = XFixesCreateRegion(d, NULL, 0);
        XFixesSetWindowShapeRegion(d, w, ShapeInput, 0, 0, region);
        XFixesDestroyRegion(d, region);
    } else {
        XFixesSetWindowShapeRegion(d, w, ShapeInput, 0, 0, None);
    }
    XSync(d, False);
    return 1;
}

static int mrw_activate(Display *d, Window w) {
    XEvent ev;
    memset(&ev, 0, sizeof(ev));
    ev.xclient.type = ClientMessage;
    ev.xclient.window = w;
    ev.xclient.message_type = XInternAtom(d, "_NET_ACTIVE_WINDOW", False);
    ev.xclient.format = 32;
    ev.xclient.data.l[0] = 2;
    ev.xclient.data.l[1] = CurrentTime;
    ev.xclient.data.l[2] = 0;
    XSendEvent(d, DefaultRootWindow(d), False, SubstructureRedirectMask | SubstructureNotifyMask, &ev);
    XSync(d, False);
    return 1;
}

static int mrw_set_focus(Display *d, Window w) {
    XSetInputFocus(d, w, RevertToPointerRoot, CurrentTime);
    XSync(d, False);
    return 1;
}

static unsigned long mrw_realize_xid(void *widget) {
    if (!widget) return 0;
    GtkWidget *w = (GtkWidget *)widget;
    if (!gtk_widget_get_realized(w)) gtk_widget_realize(w);
    GdkWindow *gw = gtk_widget_get_window(w);
    if (!gw || !GDK_IS_X11_WINDOW(gw)) return 0;
    return (unsigned long)gdk_x11_window_get_xid(gw);
}

static unsigned long mrw_widget_xid(void *widget) {
    if (!widget) return 0;
    GtkWidget *w = (GtkWidget *)widget;
    GdkWindow *gw = gtk_widget_get_window(w);
    if (!gw || !GDK_IS_X11_WINDOW(gw)) return 0;
    return (unsigned long)gdk_x11_window_get_xid(gw);
}

static Display *mrw_xfixes_open(int *evbase) {
    Display *d = XOpenDisplay(NULL);
    if (!d) return NULL;
    int ev = 0, er = 0, maj = 0, min = 0;
    if (!XFixesQueryExtension(d, &ev, &er)) {
        XCloseDisplay(d);
        return NULL;
    }
    XSetErrorHandler(mrw_xerror);
    XFixesSelectSelectionInput(d, DefaultRootWindow(d), XInternAtom(d, "CLIPBOARD", False), XFixesSetSelectionOwnerNotifyMask);
    XFlush(d);
    *evbase = ev + XFixesSelectionNotify;
    return d;
}

static int mrw_xfixes_next(Display *d) {
    XEvent ev;
    XNextEvent(d, &ev);
    return ev.type;
}

static int mrw_screen_size(Display *d, int *w, int *h) {
    Screen *s = DefaultScreenOfDisplay(d);
    if (!s) return 0;
    if (w) *w = WidthOfScreen(s);
    if (h) *h = HeightOfScreen(s);
    return 1;
}
*/
import "C"

import (
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

func init() {
	// Xlib and GDK are used from different threads; Xlib needs XInitThreads
	// before the first display connection is opened.
	C.mrw_init_threads()
}

var (
	clipOnce   sync.Once
	clipSeq    atomic.Uint32
	clipEvents = -1
)

// xWorker runs every call on the overlay's own X11 connection from one
// dedicated OS thread. Xlib's displays are safest when created and used on
// the same thread, and opening a second connection from a Go thread while
// GTK's main loop owns the first is what used to deadlock Xlib round trips
// (XInternAtom) at startup.
type xRequest struct {
	fn   func(d *C.Display) bool
	done chan bool
}

var xWorker struct {
	once sync.Once
	reqs chan *xRequest
}

// withX runs fn with the overlay's own X11 connection, opening it on first
// use on the X worker thread. The connection is separate from GDK's.
func withX(fn func(d *C.Display) bool) bool {
	xWorker.once.Do(func() {
		xWorker.reqs = make(chan *xRequest)
		go func() {
			runtime.LockOSThread()
			dpy := C.mrw_open()
			for req := range xWorker.reqs {
				if dpy == nil {
					req.done <- false
					continue
				}
				req.done <- req.fn(dpy)
			}
		}()
	})
	req := &xRequest{fn: fn, done: make(chan bool, 1)}
	xWorker.reqs <- req
	return <-req.done
}

func startClipboardMonitor() {
	clipOnce.Do(func() {
		var base C.int
		dpy := C.mrw_xfixes_open(&base)
		if dpy == nil {
			return
		}
		clipEvents = int(base)
		clipSeq.Store(1)
		go func() {
			for {
				typ := int(C.mrw_xfixes_next(dpy))
				if typ == clipEvents {
					clipSeq.Add(1)
				}
			}
		}()
	})
}

func clipboardSequence() uint32 {
	startClipboardMonitor()
	return clipSeq.Load()
}

func xPointer() (int, int, uint, bool) {
	var x, y C.int
	var mask C.uint
	ok := withX(func(d *C.Display) bool {
		return C.mrw_pointer(d, &x, &y, &mask) != 0
	})
	if !ok {
		return 0, 0, 0, false
	}
	return int(x), int(y), uint(mask), true
}

func xButtonDown(button int) bool {
	var down bool
	withX(func(d *C.Display) bool {
		down = C.mrw_button_down(d, C.int(button)) != 0
		return true
	})
	return down
}

func xKeyDown(ksym C.KeySym) bool {
	var down bool
	withX(func(d *C.Display) bool {
		down = C.mrw_key_down(d, ksym) != 0
		return true
	})
	return down
}

func xFakeKey(ksym C.KeySym, press bool) bool {
	on := C.int(0)
	if press {
		on = 1
	}
	var ok bool
	withX(func(d *C.Display) bool {
		ok = C.mrw_fake_key(d, ksym, on) != 0
		return true
	})
	return ok
}

func xMovePointer(x, y int) bool {
	var ok bool
	withX(func(d *C.Display) bool {
		ok = C.mrw_move_pointer(d, C.int(x), C.int(y)) != 0
		return true
	})
	return ok
}

// gtkSetResizable re-enables programmatic resizing of a Wails window on the
// GTK main thread.
func gtkSetResizable(widget uintptr, on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	C.mrw_set_resizable((*C.GtkWidget)(unsafe.Pointer(widget)), v)
}

// gdkSetClassTitle sets the window's WM_CLASS and titles using GDK, on the
// GTK main thread.
func gdkSetClassTitle(widget uintptr, class, title string) {
	cc, ct := C.CString(class), C.CString(title)
	defer C.free(unsafe.Pointer(cc))
	defer C.free(unsafe.Pointer(ct))
	C.mrw_gdk_set_class_title(unsafe.Pointer(widget), cc, ct)
}

// gdkSetClickThrough makes the whole window pass pointer input through using
// GDK's input shape, on the GTK main thread.
func gdkSetClickThrough(widget uintptr, on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	C.mrw_gdk_set_click_through(unsafe.Pointer(widget), v)
}

type xMonitor struct {
	name string
	rect image.Rectangle
}

// x11Monitors lists XWayland's outputs and their root coordinates.
func x11Monitors() []xMonitor {
	var out []xMonitor
	withX(func(d *C.Display) bool {
		const max = 16
		ptr := C.calloc(C.size_t(max), C.size_t(C.sizeof_MrwXMon))
		if ptr == nil {
			return false
		}
		defer C.free(ptr)
		n := int(C.mrw_monitors(d, (*C.MrwXMon)(ptr), max))
		slice := unsafe.Slice((*C.MrwXMon)(ptr), n)
		for _, m := range slice {
			out = append(out, xMonitor{
				name: C.GoString(&m.name[0]),
				rect: image.Rect(int(m.x), int(m.y), int(m.x+m.w), int(m.y+m.h)),
			})
		}
		return true
	})
	return out
}

func xActiveWindow() uintptr {
	var w uintptr
	withX(func(d *C.Display) bool {
		w = uintptr(C.mrw_active_window(d))
		if w != 0 {
			var cx, cy, cw, ch, cm C.int
			if C.mrw_geometry(d, C.Window(w), &cx, &cy, &cw, &ch, &cm) == 0 {
				w = 0
			}
		}
		return true
	})
	return w
}

func xCardinal(xid uintptr, prop string) uintptr {
	cp := C.CString(prop)
	defer C.free(unsafe.Pointer(cp))
	var v uintptr
	withX(func(d *C.Display) bool {
		v = uintptr(C.mrw_cardinal(d, C.Window(xid), cp))
		return true
	})
	return v
}

func xTextProp(xid uintptr, prop string) string {
	cp := C.CString(prop)
	defer C.free(unsafe.Pointer(cp))
	var buf [1024]C.char
	var n int
	ok := withX(func(d *C.Display) bool {
		n = int(C.mrw_text_prop(d, C.Window(xid), cp, &buf[0], 1024))
		return true
	})
	if !ok || n <= 0 {
		return ""
	}
	return C.GoString(&buf[0])
}

func xWindowList() []uintptr {
	var out []uintptr
	withX(func(d *C.Display) bool {
		var arr *C.Window
		n := int(C.mrw_window_list(d, &arr))
		if n <= 0 || arr == nil {
			return true
		}
		defer C.free(unsafe.Pointer(arr))
		items := unsafe.Slice((*C.ulong)(unsafe.Pointer(arr)), n)
		out = make([]uintptr, 0, n)
		for _, item := range items {
			out = append(out, uintptr(item))
		}
		return true
	})
	return out
}

func xGeometry(xid uintptr) (x, y, w, h int, mapped, ok bool) {
	var cx, cy, cw, ch, cm C.int
	ok = withX(func(d *C.Display) bool {
		return C.mrw_geometry(d, C.Window(xid), &cx, &cy, &cw, &ch, &cm) != 0
	})
	return int(cx), int(cy), int(cw), int(ch), cm != 0, ok
}

func xMoveResize(xid uintptr, x, y, w, h int) {
	withX(func(d *C.Display) bool {
		C.mrw_move_resize(d, C.Window(xid), C.int(x), C.int(y), C.int(w), C.int(h))
		return true
	})
}

func xMove(xid uintptr, x, y int) {
	withX(func(d *C.Display) bool {
		C.mrw_move_window(d, C.Window(xid), C.int(x), C.int(y))
		return true
	})
}

func xMapRaised(xid uintptr) {
	withX(func(d *C.Display) bool {
		C.mrw_map_raised(d, C.Window(xid))
		return true
	})
}

func xRaise(xid uintptr) {
	withX(func(d *C.Display) bool {
		C.mrw_raise(d, C.Window(xid))
		return true
	})
}

func xVisible(xid uintptr) bool {
	var v bool
	withX(func(d *C.Display) bool {
		v = C.mrw_visible(d, C.Window(xid)) != 0
		return true
	})
	return v
}

func xSetClassTitle(xid uintptr, class, title string) {
	cc, ct := C.CString(class), C.CString(title)
	defer C.free(unsafe.Pointer(cc))
	defer C.free(unsafe.Pointer(ct))
	withX(func(d *C.Display) bool {
		C.mrw_set_class_title(d, C.Window(xid), cc, ct)
		return true
	})
}

func xSetClickThrough(xid uintptr, on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	withX(func(d *C.Display) bool {
		C.mrw_set_click_through(d, C.Window(xid), v)
		return true
	})
}

func xActivate(xid uintptr) {
	withX(func(d *C.Display) bool {
		C.mrw_activate(d, C.Window(xid))
		return true
	})
}

func xSetFocus(xid uintptr) {
	withX(func(d *C.Display) bool {
		C.mrw_set_focus(d, C.Window(xid))
		return true
	})
}

func widgetRealizeXID(widget uintptr) uintptr {
	if widget == 0 {
		return 0
	}
	return uintptr(C.mrw_realize_xid(unsafe.Pointer(widget)))
}

func widgetXID(widget uintptr) uintptr {
	if widget == 0 {
		return 0
	}
	return uintptr(C.mrw_widget_xid(unsafe.Pointer(widget)))
}

func xKeyDownSymbol(name string) bool {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	ks := C.XStringToKeysym(cs)
	if ks == 0 {
		return false
	}
	return xKeyDown(ks)
}

func xFakeKeySymbol(name string, press bool) bool {
	cs := C.CString(name)
	defer C.free(unsafe.Pointer(cs))
	ks := C.XStringToKeysym(cs)
	if ks == 0 {
		return false
	}
	return xFakeKey(ks, press)
}

func xScreenRect() (image.Rectangle, bool) {
	var w, h C.int
	ok := withX(func(d *C.Display) bool {
		return C.mrw_screen_size(d, &w, &h) != 0
	})
	if !ok || w <= 0 || h <= 0 {
		return image.Rectangle{}, false
	}
	return image.Rect(0, 0, int(w), int(h)), true
}
