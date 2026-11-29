//go:build linux && cgo

// Linux 原生界面：Go 逻辑 + Xlib/Xft 自绘。
// 只用系统自带的图形库（libX11/libXft/libfontconfig），不打包任何第三方运行时。
package main

/*
#cgo pkg-config: xft x11 fontconfig xrender
#cgo CFLAGS: -I/usr/include/freetype2
#include <X11/Xlib.h>
#include <X11/Xft/Xft.h>
#include <X11/Xatom.h>
#include <X11/Xutil.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

typedef struct {
	int type;          // 1=expose 2=down 3=up 4=move 5=key 6=resize 7=drop 9=wheel 10=dragover
	int x, y;
	int button;
	int w, h;
	char uris[8192];
} qp_event;

static Display *dpy;
static Window win;
static Pixmap back = 0;
static GC gc;
static XftDraw *xftdraw;
static Visual *vis;
static Colormap cmap;
static int scr, depth, winw, winh;
static Atom a_utf8, a_uri, a_dnd_aware, a_dnd_enter, a_dnd_position, a_dnd_status, a_dnd_drop, a_dnd_finished, a_dnd_selection;
static char drop_buf[8192];

typedef struct { int size; int bold; XftFont *f; } fontent;
static fontent fonts[16];
static int nfonts = 0;

static int qp_init(int w, int h, const char *title) {
	dpy = XOpenDisplay(NULL);
	if (!dpy) return -1;
	scr = DefaultScreen(dpy);
	vis = DefaultVisual(dpy, scr);
	depth = DefaultDepth(dpy, scr);
	cmap = DefaultColormap(dpy, scr);
	XSetWindowAttributes swa;
	swa.background_pixel = 0x0B1220;
	swa.border_pixel = 0;
	win = XCreateWindow(dpy, RootWindow(dpy, scr), 0, 0, w, h, 0, depth, InputOutput, vis,
		CWBackPixel | CWBorderPixel, &swa);
	XStoreName(dpy, win, title);
	XSelectInput(dpy, win, ExposureMask | ButtonPressMask | ButtonReleaseMask |
		PointerMotionMask | KeyPressMask | StructureNotifyMask);
	gc = XCreateGC(dpy, win, 0, NULL);
	back = XCreatePixmap(dpy, win, w, h, depth);
	xftdraw = XftDrawCreate(dpy, back, vis, cmap);
	winw = w; winh = h;

	a_utf8 = XInternAtom(dpy, "UTF8_STRING", False);
	a_uri = XInternAtom(dpy, "text/uri-list", False);
	a_dnd_aware = XInternAtom(dpy, "XdndAware", False);
	a_dnd_enter = XInternAtom(dpy, "XdndEnter", False);
	a_dnd_position = XInternAtom(dpy, "XdndPosition", False);
	a_dnd_status = XInternAtom(dpy, "XdndStatus", False);
	a_dnd_drop = XInternAtom(dpy, "XdndDrop", False);
	a_dnd_finished = XInternAtom(dpy, "XdndFinished", False);
	a_dnd_selection = XInternAtom(dpy, "XdndSelection", False);
	long ver = 5;
	XChangeProperty(dpy, win, a_dnd_aware, XA_ATOM, 32, PropModeReplace, (unsigned char *)&ver, 1);

	XMapWindow(dpy, win);
	XFlush(dpy);
	return 0;
}

static XftFont *qp_font(int size, int bold) {
	for (int i = 0; i < nfonts; i++)
		if (fonts[i].size == size && fonts[i].bold == bold) return fonts[i].f;
	char spec[256];
	const char *fam = bold ? "Noto Sans CJK SC:weight=bold" : "Noto Sans CJK SC:weight=regular";
	snprintf(spec, sizeof(spec), "%s:size=%d:antialias=true:hintstyle=hintslight", fam, size);
	XftFont *f = XftFontOpenName(dpy, scr, spec);
	if (!f) {
		snprintf(spec, sizeof(spec), "sans:size=%d", size);
		f = XftFontOpenName(dpy, scr, spec);
	}
	if (!f) return NULL;
	if (nfonts < 16) { fonts[nfonts].size = size; fonts[nfonts].bold = bold; fonts[nfonts].f = f; nfonts++; }
	return f;
}

static void qp_begin(void) {
	XSetForeground(dpy, gc, 0x0B1220);
	XFillRectangle(dpy, back, gc, 0, 0, winw, winh);
}

static void qp_end(void) {
	XCopyArea(dpy, back, win, gc, 0, 0, winw, winh, 0, 0);
	XFlush(dpy);
}

static void qp_fill(int x, int y, int w, int h, unsigned int rgb) {
	if (w <= 0 || h <= 0) return;
	XSetForeground(dpy, gc, rgb & 0xffffff);
	XFillRectangle(dpy, back, gc, x, y, w, h);
}

static void qp_round(int x, int y, int w, int h, int r, unsigned int rgb) {
	if (w <= 0 || h <= 0) return;
	if (r > h / 2) r = h / 2;
	if (r > w / 2) r = w / 2;
	XSetForeground(dpy, gc, rgb & 0xffffff);
	if (r <= 0) { XFillRectangle(dpy, back, gc, x, y, w, h); return; }
	XFillRectangle(dpy, back, gc, x + r, y, w - 2 * r, h);
	XFillRectangle(dpy, back, gc, x, y + r, r, h - 2 * r);
	XFillRectangle(dpy, back, gc, x + w - r, y + r, r, h - 2 * r);
	int d = 2 * r;
	XFillArc(dpy, back, gc, x, y, d, d, 90 * 64, 90 * 64);
	XFillArc(dpy, back, gc, x + w - d, y, d, d, 0, 90 * 64);
	XFillArc(dpy, back, gc, x, y + h - d, d, d, 180 * 64, 90 * 64);
	XFillArc(dpy, back, gc, x + w - d, y + h - d, d, d, 270 * 64, 90 * 64);
}

static void qp_circle(int x, int y, int r, unsigned int rgb) {
	XSetForeground(dpy, gc, rgb & 0xffffff);
	XFillArc(dpy, back, gc, x - r, y - r, 2 * r, 2 * r, 0, 360 * 64);
}

static int qp_measure(const char *s, int size, int bold) {
	XftFont *f = qp_font(size, bold);
	if (!f) return 0;
	XGlyphInfo ext;
	XftTextExtentsUtf8(dpy, f, (const FcChar8 *)s, strlen(s), &ext);
	return ext.xOff;
}

static int qp_text(int x, int y, const char *s, int size, int bold, unsigned int rgb) {
	XftFont *f = qp_font(size, bold);
	if (!f) return 0;
	XRenderColor rc;
	rc.alpha = 0xffff;
	rc.red = ((rgb >> 16) & 0xff) * 257;
	rc.green = ((rgb >> 8) & 0xff) * 257;
	rc.blue = (rgb & 0xff) * 257;
	XftColor c;
	if (!XftColorAllocValue(dpy, vis, cmap, &rc, &c)) return 0;
	XftDrawStringUtf8(xftdraw, &c, f, x, y, (const FcChar8 *)s, strlen(s));
	XGlyphInfo ext;
	XftTextExtentsUtf8(dpy, f, (const FcChar8 *)s, strlen(s), &ext);
	XftColorFree(dpy, vis, cmap, &c);
	return ext.xOff;
}

static int qp_read_uris(Window src, Atom prop) {
	Atom type; int fmt; unsigned long n, after; unsigned char *data = NULL;
	if (XGetWindowProperty(dpy, src, prop, 0, 65536, False, AnyPropertyType,
		&type, &fmt, &n, &after, &data) != Success || !data) return 0;
	size_t k = 0;
	for (unsigned long i = 0; i < n && k < sizeof(drop_buf) - 1; i++) {
		if (data[i] == '\r') continue;
		drop_buf[k++] = (char)data[i];
	}
	drop_buf[k] = 0;
	XFree(data);
	return (int)k;
}

static int qp_poll(qp_event *out) {
	while (XPending(dpy)) {
		XEvent e;
		if (XNextEvent(dpy, &e) != 0) break;
		if (e.type == Expose) { out->type = 1; return 1; }
		if (e.type == ConfigureNotify) {
			if (e.xconfigure.width != winw || e.xconfigure.height != winh) {
				winw = e.xconfigure.width; winh = e.xconfigure.height;
				if (back) XFreePixmap(dpy, back);
				back = XCreatePixmap(dpy, win, winw, winh, depth);
				if (xftdraw) XftDrawDestroy(xftdraw);
				xftdraw = XftDrawCreate(dpy, back, vis, cmap);
				out->type = 6; out->w = winw; out->h = winh; return 1;
			}
		}
		if (e.type == ButtonPress) {
			if (e.xbutton.button == 4 || e.xbutton.button == 5) {
				out->type = 9; out->button = (e.xbutton.button == 4) ? -1 : 1;
				out->x = e.xbutton.x; out->y = e.xbutton.y; return 1;
			}
			out->type = 2; out->button = e.xbutton.button;
			out->x = e.xbutton.x; out->y = e.xbutton.y; return 1;
		}
		if (e.type == ButtonRelease) {
			out->type = 3; out->button = e.xbutton.button;
			out->x = e.xbutton.x; out->y = e.xbutton.y; return 1;
		}
		if (e.type == MotionNotify) {
			out->type = 4; out->x = e.xmotion.x; out->y = e.xmotion.y; return 1;
		}
		if (e.type == KeyPress) { out->type = 5; out->button = (int)e.xkey.keycode; return 1; }
		if (e.type == ClientMessage) {
			Atom t = e.xclient.message_type;
			if (t == a_dnd_position) {
				Window src = (Window)e.xclient.data.l[0];
				XEvent reply;
				memset(&reply, 0, sizeof(reply));
				reply.xclient.type = ClientMessage;
				reply.xclient.window = src;
				reply.xclient.message_type = a_dnd_status;
				reply.xclient.format = 32;
				reply.xclient.data.l[0] = win;
				reply.xclient.data.l[1] = 1;
				reply.xclient.data.l[4] = None;
				XSendEvent(dpy, src, False, NoEventMask, &reply);
				out->type = 10;
				out->x = (int)((e.xclient.data.l[2] >> 16) & 0xffff);
				out->y = (int)(e.xclient.data.l[2] & 0xffff);
				return 1;
			}
			if (t == a_dnd_drop) {
				Window src = (Window)e.xclient.data.l[0];
				XConvertSelection(dpy, a_dnd_selection, a_uri, a_dnd_selection, win, CurrentTime);
				XFlush(dpy);
				int waited = 0;
				while (waited < 400) {
					if (!XPending(dpy)) { XFlush(dpy); waited++; continue; }
					XEvent s;
					XNextEvent(dpy, &s);
					if (s.type == SelectionNotify) {
						if (s.xselection.property != None) qp_read_uris(win, s.xselection.property);
						break;
					}
				}
				XEvent fin;
				memset(&fin, 0, sizeof(fin));
				fin.xclient.type = ClientMessage;
				fin.xclient.window = src;
				fin.xclient.message_type = a_dnd_finished;
				fin.xclient.format = 32;
				fin.xclient.data.l[0] = win;
				fin.xclient.data.l[1] = 1;
				XSendEvent(dpy, src, False, NoEventMask, &fin);
				out->type = 7;
				strncpy(out->uris, drop_buf, sizeof(out->uris) - 1);
				return 1;
			}
		}
	}
	return 0;
}

static void qp_close(void) {
	if (xftdraw) XftDrawDestroy(xftdraw);
	if (back) XFreePixmap(dpy, back);
	if (dpy) XCloseDisplay(dpy);
}

static void qp_size(int *w, int *h) { *w = winw; *h = winh; }
static void qp_warp_hint(void) { }
*/
import "C"

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// ---------------- 主题色 ----------------

const (
	cBg     uint = 0x0B1220
	cPanel  uint = 0x121A2A
	cPanel2 uint = 0x182234
	cLine   uint = 0x223047
	cText   uint = 0xE8EEF9
	cMuted  uint = 0x7C8BA6
	cMuted2 uint = 0x5A6883
	cAccent uint = 0x4F8CFF
	cOk     uint = 0x3DDC97
	cDanger uint = 0xFF6B6B
	cWhite  uint = 0xFFFFFF
)

func fill(x, y, w, h int, c uint)          { C.qp_fill(C.int(x), C.int(y), C.int(w), C.int(h), C.uint(c)) }
func roundRect(x, y, w, h, r int, c uint)  { C.qp_round(C.int(x), C.int(y), C.int(w), C.int(h), C.int(r), C.uint(c)) }
func disc(cx, cy, r int, c uint)           { C.qp_circle(C.int(cx), C.int(cy), C.int(r), C.uint(c)) }

func text(x, y int, s string, size int, bold bool, c uint) int {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	b := C.int(0)
	if bold {
		b = 1
	}
	return int(C.qp_text(C.int(x), C.int(y), cs, C.int(size), b, C.uint(c)))
}

func measure(s string, size int, bold bool) int {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	b := C.int(0)
	if bold {
		b = 1
	}
	return int(C.qp_measure(cs, C.int(size), b))
}

func ellipsis(s string, size int, bold bool, max int) string {
	if measure(s, size, bold) <= max {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if measure(string(r)+"…", size, bold) <= max {
			return string(r) + "…"
		}
	}
	return string(r) + "…"
}

// ---------------- 状态 ----------------

type gPeer struct {
	ID, Name, OS, IP string
	Port             int
}

type gItem struct {
	Abs  string
	Rel  string
	Size int64
	Root string // 来自拖入的顶层目录名，非空表示折叠成一行
}

type gGroup struct {
	Title  string
	Folder bool
	Items  []gItem
	Size   int64
}

type gRect struct{ X, Y, W, H int }

func (r gRect) hit(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

type gState struct {
	peers   []gPeer
	sel     int
	queue   []gItem
	files   []map[string]any
	auto    bool
	saveDir string
	meName  string
	meAddr  string

	sending  bool
	progress float64
	tip      string
	tipKind  int // 0=普通 1=成功 2=错误

	offers   []map[string]any
	offerIdx int
	offerUID string
	offerDir string // 本批选择的目录，空表示默认

	// 设置面板：cgo 手绘界面没有文本输入控件，这里只做只读展示 + 打开配置文件
	settings bool
	cfg      map[string]any
	cfgPath  string
	cfgSrc   string
	cfgEff   map[string]any

	picking  bool
	pickPath string
	pickDirs []string
	pickSel  int
	pickTop  int

	mouseX, mouseY int
	dragging       bool
	peerTop        int

	btn struct {
		quit, add, send, auto, open, choose, accept, reject, pickOK, pickUp liHit
		gear, cfgOpen, cfgClose                                           liHit
	}
	peerHits []gHit
	queueHits []gHit
	pickHits []gHit
	lastPickClickI int
	lastPickAt     time.Time
}

type liHit struct {
	r    gRect
	hot  bool
	on   bool
	text string
}

type gHit struct {
	r gRect
	i int
}

var ui = &gState{sel: -1, offerIdx: -1}

// 与内核通信用的实例文件，与命令行实例分开，避免互相覆盖
var guiInstancePath string

func jsonGet(urlPath string, out any) error {
	base := coreBase()
	if base == "" {
		return fmt.Errorf("内核未就绪")
	}
	b, err := httpGetJSON("http://" + base + urlPath)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func jsonPost(urlPath string, body any) map[string]any {
	base := coreBase()
	if base == "" {
		return map[string]any{"error": "内核未就绪"}
	}
	b, _ := json.Marshal(body)
	r, err := httpPostJSON("http://"+base+urlPath, b, 20*time.Second)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var m map[string]any
	if json.Unmarshal(r, &m) != nil {
		return map[string]any{"error": "响应解析失败"}
	}
	return m
}

var coreBaseCache struct {
	at     time.Time
	base   string
}

func coreBase() string {
	if time.Since(coreBaseCache.at) < 800*time.Millisecond && coreBaseCache.base != "" {
		return coreBaseCache.base
	}
	b, err := os.ReadFile(guiInstancePath)
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	p, _ := m["port"].(float64)
	if p <= 0 {
		return ""
	}
	coreBaseCache.at = time.Now()
	coreBaseCache.base = fmt.Sprintf("127.0.0.1:%d", int(p))
	return coreBaseCache.base
}

func humanBytes(n int64) string {
	f := float64(n)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func groups() []gGroup {
	var order []string
	byKey := map[string][]gItem{}
	for _, it := range ui.queue {
		k := it.Abs
		if it.Root != "" {
			k = "D:" + it.Root
		}
		if _, ok := byKey[k]; !ok {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], it)
	}
	out := make([]gGroup, 0, len(order))
	for _, k := range order {
		items := byKey[k]
		var sz int64
		for _, x := range items {
			sz += x.Size
		}
		g := gGroup{Items: items, Size: sz, Folder: items[0].Root != ""}
		if g.Folder {
			g.Title = items[0].Root
		} else {
			g.Title = items[0].Rel
		}
		out = append(out, g)
	}
	return out
}

func sortDirs(names []string) {
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
}

// 打开目录用系统文件管理器
func openPath(p string) {
	tryRun("xdg-open", p)
}

func tryRun(name string, args ...string) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func baseName(p string) string { return filepath.Base(p) }

// ---------------- 渲染 ----------------



func drawTopBar(w int) {
	fill(0, 0, w, 64, cBg)
	roundRect(20, 15, 34, 34, 10, cAccent)
	text(28, 40, "快", 17, true, cWhite)
	text(64, 31, "快鸽", 18, true, cText)
	text(64, 51, "局域网文件快传", 11, false, cMuted)

	addr := ui.meAddr
	aw := measure(addr, 12, false)
	text(w-116-aw, 39, addr, 12, false, cMuted)
	nw := measure(ui.meName, 12, false)
	text(w-116-aw-16-nw, 39, ui.meName, 12, false, cText)

	q := gRect{X: w - 52, Y: 16, W: 32, H: 32}
	ui.btn.quit.r = q
	hot := inRect(q.X, q.Y, q.W, q.H)
	roundRect(q.X, q.Y, q.W, q.H, 9, pick(hot, cPanel2, cBg))
	text(q.X+11, q.Y+22, "×", 16, false, pick(hot, cText, cMuted))

	g := gRect{X: w - 96, Y: 16, W: 32, H: 32}
	ui.btn.gear.r = g
	ghot := inRect(g.X, g.Y, g.W, g.H)
	roundRect(g.X, g.Y, g.W, g.H, 9, pick(ghot, cPanel2, cBg))
	iconGear(g.X+16, g.Y+16, pick(ghot, cText, cMuted), pick(ghot, cPanel2, cBg))
}

func pick(cond bool, a, b uint) uint {
	if cond {
		return a
	}
	return b
}

func inRect(x, y, w, h int) bool {
	return ui.mouseX >= x && ui.mouseX < x+w && ui.mouseY >= y && ui.mouseY < y+h
}

func drawSidebar(h int) {
	x, y, w := 20, 84, 268
	fill(x, y, w, h-y-20, cPanel)
	roundRect(x, y, w, h-y-20, 14, cPanel)
	text(x+18, y+30, "附近设备", 12, false, cMuted)

	ui.peerHits = ui.peerHits[:0]
	cy := y + 46
	for i, p := range ui.peers {
		if cy+56 > h-70 {
			break
		}
		r := gRect{X: x + 8, Y: cy, W: w - 16, H: 54}
		sel := i == ui.sel
		if sel {
			roundRect(r.X, r.Y, r.W, r.H, 10, 0x24406E)
		}
		disc(r.X+30, r.Y+27, 17, hashColor(p.ID+p.Name))
		initial := "?"
		if p.Name != "" {
			initial = strings.ToUpper(string([]rune(p.Name)[0]))
		}
		text(r.X+22, r.Y+33, initial, 14, true, cWhite)
		text(r.X+56, r.Y+24, ellipsis(p.Name, 13, true, r.W-70), 13, true, cText)
		text(r.X+56, r.Y+42, ellipsis(osName(p.OS)+" · "+p.IP, 11, false, r.W-70), 11, false, cMuted2)
		ui.peerHits = append(ui.peerHits, gHit{r: r, i: i})
		cy += 58
	}
	if len(ui.peers) == 0 {
		text(x+18, cy+18, "正在搜索同网段设备…", 11, false, cMuted2)
	}

	add := gRect{X: x + 8, Y: h - 62, W: w - 16, H: 36}
	ui.btn.add.r = add
	text(add.X+14, add.Y+23, "+ 手动添加设备", 12, false, cMuted)
}

func drawDropZone(x, y, w int) int {
	r := gRect{X: x, Y: y, W: w, H: 150}
	roundRect(r.X, r.Y, r.W, r.H, 14, cPanel)
	text(r.X+r.W/2-8, r.Y+56, "↓", 26, false, cAccent)
	t1 := "拖拽文件到这里"
	text(r.X+(r.W-measure(t1, 15, true))/2, r.Y+86, t1, 15, true, cText)
	t2 := "或点击选择文件 · 支持多选与文件夹"
	if len(ui.queue) > 0 {
		var sz int64
		for _, it := range ui.queue {
			sz += it.Size
		}
		t2 = fmt.Sprintf("已选 %d 个文件，共 %s", len(ui.queue), humanBytes(sz))
	}
	text(r.X+(r.W-measure(t2, 11, false))/2, r.Y+108, t2, 11, false, cMuted2)
	return r.Y + r.H
}

func drawQueue(x, y, w, bottom int) int {
	ui.queueHits = ui.queueHits[:0]
	cy := y
	for gi, g := range groups() {
		if cy+44 > bottom {
			break
		}
		r := gRect{X: x, Y: cy + 8, W: w, H: 40}
		roundRect(r.X, r.Y, r.W, r.H, 9, cPanel)
		if g.Folder {
			iconFolder(r.X+12, r.Y+15, cAccent)
		} else {
			iconFile(r.X+13, r.Y+13, cMuted)
		}
		title := ellipsis(g.Title, 12, false, r.W-260)
		text(r.X+32, r.Y+25, title, 12, false, cText)
		meta := humanBytes(g.Size)
		if g.Folder {
			meta = fmt.Sprintf("%d 个文件 · %s", len(g.Items), humanBytes(g.Size))
		}
		mw := measure(meta, 11, false)
		text(r.X+r.W-30-mw, r.Y+25, meta, 11, false, cMuted2)
		text(r.X+r.W-22, r.Y+25, "✕", 11, false, cMuted2)
		ui.queueHits = append(ui.queueHits, gHit{r: r, i: gi})
		cy += 48
	}
	return cy
}

func drawRecvPanel(x, y, w, h int) {
	r := gRect{X: x, Y: y, W: w, H: h}
	roundRect(r.X, r.Y, r.W, r.H, 14, cPanel)
	text(r.X+18, r.Y+30, "接收的文件", 12, false, cMuted)

	// 自动接收开关
	auto := gRect{X: r.X + r.W - 260, Y: r.Y + 14, W: 96, H: 24}
	ui.btn.auto.r = auto
	box := gRect{X: auto.X, Y: auto.Y + 3, W: 16, H: 16}
	roundRect(box.X, box.Y, box.W, box.H, 4, pick(ui.auto, cAccent, cPanel2))
	if ui.auto {
		text(box.X+4, box.Y+13, "✓", 10, true, cWhite)
	}
	text(auto.X+24, auto.Y+16, "自动接收", 11, false, cMuted)

	open := gRect{X: r.X + r.W - 96, Y: r.Y + 14, W: 78, H: 24}
	ui.btn.open.r = open
	text(open.X, open.Y+16, "打开目录", 11, false, cMuted)

	if len(ui.files) == 0 {
		t := "还没有收到文件"
		text(r.X+(r.W-measure(t, 12, false))/2, r.Y+r.H/2, t, 12, false, cMuted2)
		return
	}
	cy := r.Y + 52
	for i, f := range ui.files {
		if cy+40 > r.Y+r.H-10 || i > 8 {
			break
		}
		name, _ := f["name"].(string)
		text(r.X+18, cy+16, ellipsis(name, 12, false, r.W-220), 12, false, cText)
		from, _ := f["from"].(string)
		text(r.X+18, cy+32, ellipsis(from, 10, false, r.W-220), 10, false, cMuted2)
		sz, _ := f["size"].(float64)
		text(r.X+r.W-100, cy+24, humanBytes(int64(sz)), 11, false, cMuted2)
		cy += 44
	}
}

func drawSendBar(x, y, w int) {
	target := "请选择接收设备"
	if ui.sel >= 0 && ui.sel < len(ui.peers) {
		target = "发送给 " + ui.peers[ui.sel].Name + " · " + ui.peers[ui.sel].IP
	}
	if len(ui.queue) == 0 {
		target = "先选择左侧设备，再拖入文件"
	}
	text(x+8, y+26, target, 12, false, pick(ui.sel >= 0 && len(ui.queue) > 0, cText, cMuted))

	btn := gRect{X: x + w - 108, Y: y + 8, W: 100, H: 34}
	ui.btn.send.r = btn
	enabled := ui.sel >= 0 && len(ui.queue) > 0 && !ui.sending
	roundRect(btn.X, btn.Y, btn.W, btn.H, 9, pick(enabled, cAccent, cPanel2))
	t := "发送"
	tw := measure(t, 13, true)
	text(btn.X+(btn.W-tw)/2, btn.Y+22, t, 13, true, pick(enabled, cWhite, cMuted2))

	if ui.tip != "" {
		c := cMuted
		if ui.tipKind == 1 {
			c = cOk
		} else if ui.tipKind == 2 {
			c = cDanger
		}
		text(x+8, y+52, ellipsis(ui.tip, 11, false, w-140), 11, false, c)
	}
	if ui.sending {
		track := gRect{X: x + 8, Y: y + 58, W: w - 130, H: 6}
		roundRect(track.X, track.Y, track.W, track.H, 3, cPanel2)
		fw := int(float64(track.W) * ui.progress)
		if fw > 2 {
			roundRect(track.X, track.Y, fw, track.H, 3, cAccent)
		}
	}
}

func osName(os string) string {
	switch strings.ToLower(os) {
	case "macos", "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	if os == "" {
		return "未知"
	}
	return os
}

func hashColor(s string) uint {
	var h uint32 = 2166136261
	for _, c := range []byte(s) {
		h = (h ^ uint32(c)) * 16777619
	}
	palette := []uint{0x4F8CFF, 0x6C5CE7, 0x00B894, 0xE17055, 0xD63031, 0x0984E3, 0xE84393, 0xF0932B}
	return palette[int(h)%len(palette)]
}

// ---------------- HTTP ----------------

func httpGetJSON(u string) ([]byte, error) {
	cl := newHTTPClient(5 * time.Second)
	resp, err := cl.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

type progReader struct {
	r    io.Reader
	done int64
	fn   func(int64)
}

func (p *progReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		if p.fn != nil {
			p.fn(p.done)
		}
	}
	return n, err
}

// guiUpload 以原始字节流上传单个文件（支持断点续传）
func guiUpload(base string, f gItem, offerID string, start int64, onProg func(sent int64)) error {
	fh, err := os.Open(f.Abs)
	if err != nil {
		return err
	}
	defer fh.Close()
	if start > 0 {
		if _, err := fh.Seek(start, io.SeekStart); err != nil {
			return err
		}
	}
	pr := &progReader{r: io.LimitReader(fh, f.Size-start), fn: onProg}
	q := url.Values{}
	q.Set("offer", offerID)
	req, err := http.NewRequest("POST", base+"/api/upload?"+q.Encode(), pr)
	if err != nil {
		return err
	}
	req.ContentLength = f.Size - start
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-QP-Rel", url.QueryEscape(f.Rel))
	req.Header.Set("X-QP-Offset", strconv.FormatInt(start, 10))
	cl := newHTTPClient(0)
	resp, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	var rr struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(rb, &rr)
	if !rr.OK {
		if rr.Error != "" {
			return fmt.Errorf("%s", rr.Error)
		}
		return fmt.Errorf("对方返回错误 (HTTP %d)", resp.StatusCode)
	}
	return nil
}

// ---------------- 拖入内容收集 ----------------

func collectDropped(paths []string) ([]gItem, error) {
	var out []gItem
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			root := filepath.Base(p)
			base := filepath.Dir(p)
			err := filepath.Walk(p, func(fp string, info os.FileInfo, err error) error {
				if err != nil || info == nil || info.IsDir() {
					return nil
				}
				if !info.Mode().IsRegular() {
					return nil
				}
				rel, err := filepath.Rel(base, fp)
				if err != nil {
					rel = filepath.Join(root, filepath.Base(fp))
				}
				out = append(out, gItem{Abs: fp, Rel: filepath.ToSlash(rel), Size: info.Size(), Root: root})
				return nil
			})
			if err != nil {
				return nil, err
			}
		} else if st.Mode().IsRegular() {
			out = append(out, gItem{Abs: p, Rel: filepath.Base(p), Size: st.Size()})
		}
	}
	return out, nil
}

func parseURIs(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "file://") {
			line = strings.TrimPrefix(line, "file://")
			if i := strings.IndexByte(line, '\n'); i >= 0 {
				line = line[:i]
			}
			line = unescapePath(line)
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func unescapePath(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			var v int
			if _, err := fmt.Sscanf(s[i+1:i+3], "%02x", &v); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ---------------- 主渲染 ----------------

func render() {
	C.qp_begin()
	var cw, ch C.int
	C.qp_size(&cw, &ch)
	w, h := int(cw), int(ch)

	drawTopBar(w)

	sideW := 308
	drawSidebar(h)

	x := sideW
	rw := w - sideW - 20
	if rw < 300 {
		rw = 300
	}

	dropBottom := drawDropZone(x, 84, rw)
	qy := drawQueue(x, dropBottom, rw, h-260)
	_ = qy

	drawSendBar(x, h-190, rw)
	drawRecvPanel(x, h-140, rw, 120)

	if ui.settings {
		drawSettings(w, h)
	} else if ui.picking {
		drawPicker(w, h)
	} else if ui.offerIdx >= 0 && ui.offerIdx < len(ui.offers) {
		drawOffer(w, h)
	}

	C.qp_end()
}

// ---------------- 小图标（自绘，不依赖字体字形） ----------------

// iconGear 以 (cx,cy) 为中心画一个齿轮，bg 用于挖出中心孔
func iconGear(cx, cy int, col, bg uint) {
	offs := [8][2]int{{0, -8}, {6, -6}, {8, 0}, {6, 6}, {0, 8}, {-6, 6}, {-8, 0}, {-6, -6}}
	for _, o := range offs {
		roundRect(cx+o[0]-1, cy+o[1]-1, 4, 4, 1, col)
	}
	disc(cx, cy, 9, col)
	disc(cx, cy, 4, bg)
}

// iconFolder 画一个 14x11 的文件夹图标，左上角 (x,y)
func iconFolder(x, y int, col uint) {	roundRect(x+1, y, 6, 3, 1, col)
	roundRect(x, y+2, 14, 9, 2, col)
}

// iconFile 画一个 11x13 的文件图标，左上角 (x,y)
func iconFile(x, y int, col uint) {
	roundRect(x+1, y, 10, 13, 2, col)
}

// ---------------- 接收弹窗 ----------------

func offerField(o map[string]any, k string) any { return o[k] }

func drawOffer(w, h int) {
	if dbg := os.Getenv("QP_GUI_DEBUG"); dbg != "" {
		f, _ := os.OpenFile(dbg+".rect", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if f != nil {
			fmt.Fprintf(f, "w=%d h=%d\n", w, h)
			f.Close()
		}
	}
	o := ui.offers[ui.offerIdx]
	fill(0, 0, w, h, 0x05080F)
	bw, bh := 460, 400
	bx, by := (w-bw)/2, (h-bh)/2
	roundRect(bx, by, bw, bh, 16, cPanel)
	from, _ := o["from_name"].(string)
	fromIP, _ := o["from_ip"].(string)
	text(bx+24, by+40, ellipsis(from+" 想发送文件", 15, true, bw-48), 15, true, cText)

	files, _ := o["files"].([]any)
	var total int64
	for _, f := range files {
		if m, ok := f.(map[string]any); ok {
			if s, ok := m["size"].(float64); ok {
				total += int64(s)
			}
		}
	}
	text(bx+24, by+64, fmt.Sprintf("%s · %d 个文件，共 %s", fromIP, len(files), humanBytes(total)), 11, false, cMuted)

	cy := by + 92
	for i, f := range files {
		if i > 6 || cy > by+bh-140 {
			break
		}
		m, _ := f.(map[string]any)
		name, _ := m["name"].(string)
		sz, _ := m["size"].(float64)
		text(bx+28, cy, ellipsis(name, 12, false, bw-140), 12, false, cText)
		text(bx+bw-100, cy, humanBytes(int64(sz)), 11, false, cMuted2)
		cy += 24
	}
	if len(files) > 7 {
		text(bx+28, cy, fmt.Sprintf("…等 %d 个文件", len(files)), 11, false, cMuted2)
		cy += 22
	}

	// 保存位置
	sy := by + bh - 116
	roundRect(bx+20, sy, bw-40, 44, 9, cPanel2)
	dir := ui.offerDir
	if dir == "" {
		dir = ui.saveDir
	}
	if dir == "" {
		dir = "默认目录"
	}
	text(bx+32, sy+24, "保存到", 10, false, cMuted2)
	text(bx+32, sy+38, ellipsis(dir, 11, false, bw-160), 11, false, cText)
	cho := gRect{X: bx + bw - 100, Y: sy + 10, W: 72, H: 24}
	ui.btn.choose.r = cho
	roundRect(cho.X, cho.Y, cho.W, cho.H, 7, cPanel)
	text(cho.X+12, cho.Y+16, "更改…", 11, false, cAccent)

	// 按钮
	rb := gRect{X: bx + bw - 200, Y: by + bh - 56, W: 84, H: 34}
	ab := gRect{X: bx + bw - 106, Y: by + bh - 56, W: 84, H: 34}
	ui.btn.reject.r = rb
	ui.btn.accept.r = ab
	roundRect(rb.X, rb.Y, rb.W, rb.H, 9, cPanel2)
	t := "拒绝"
	text(rb.X+(rb.W-measure(t, 12, false))/2, rb.Y+22, t, 12, false, cMuted)
	roundRect(ab.X, ab.Y, ab.W, ab.H, 9, cAccent)
	t2 := "接收"
	text(ab.X+(ab.W-measure(t2, 12, true))/2, ab.Y+22, t2, 12, true, cWhite)
}

// ---------------- 目录选择器 ----------------

func loadPickDirs(p string) {
	ent, err := os.ReadDir(p)
	var dirs []string
	if err == nil {
		for _, e := range ent {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				dirs = append(dirs, e.Name())
			}
		}
	}
	sortDirs(dirs)
	ui.pickDirs = dirs
	ui.pickSel = 0
	ui.pickTop = 0
}

func drawPicker(w, h int) {
	fill(0, 0, w, h, 0x05080F)
	bw, bh := 520, 460
	bx, by := (w-bw)/2, (h-bh)/2
	roundRect(bx, by, bw, bh, 16, cPanel)
	text(bx+22, by+34, "选择保存位置", 14, true, cText)
	text(bx+22, by+56, ellipsis(ui.pickPath, 10, false, bw-44), 10, false, cMuted2)

	up := gRect{X: bx + bw - 90, Y: by + 18, W: 68, H: 26}
	ui.btn.pickUp.r = up
	roundRect(up.X, up.Y, up.W, up.H, 7, cPanel2)
	text(up.X+12, up.Y+17, "上一级", 11, false, cMuted)

	ui.pickHits = ui.pickHits[:0]
	ly := by + 74
	maxRows := (bh - 160) / 28
	for i := ui.pickTop; i < len(ui.pickDirs) && i < ui.pickTop+maxRows; i++ {
		r := gRect{X: bx + 16, Y: ly, W: bw - 32, H: 26}
		if i == ui.pickSel {
			roundRect(r.X, r.Y, r.W, r.H, 6, 0x1E2C44)
		}
		iconFolder(r.X+10, r.Y+8, cMuted2)
		text(r.X+32, r.Y+18, ellipsis(ui.pickDirs[i], 12, false, bw-80), 12, false, cText)
		ui.pickHits = append(ui.pickHits, gHit{r: r, i: i})
		ly += 28
	}
	if len(ui.pickDirs) == 0 {
		text(bx+24, ly+8, "（没有子目录）", 11, false, cMuted2)
	}

	ok := gRect{X: bx + bw - 200, Y: by + bh - 52, W: 84, H: 34}
	cancel := gRect{X: bx + bw - 106, Y: by + bh - 52, W: 84, H: 34}
	ui.btn.pickOK.r = ok
	ui.btn.reject.r = cancel
	roundRect(ok.X, ok.Y, ok.W, ok.H, 9, cAccent)
	t := "选定"
	text(ok.X+(ok.W-measure(t, 12, true))/2, ok.Y+22, t, 12, true, cWhite)
	roundRect(cancel.X, cancel.Y, cancel.W, cancel.H, 9, cPanel2)
	t2 := "取消"
	text(cancel.X+(cancel.W-measure(t2, 12, false))/2, cancel.Y+22, t2, 12, false, cMuted)
}

// ---------------- 交互 ----------------

func onDrop(uris string) {
	paths := parseURIs(uris)
	if len(paths) == 0 {
		return
	}
	items, err := collectDropped(paths)
	if err != nil {
		setTip("读取拖入内容失败: "+err.Error(), 2)
		return
	}
	if len(items) == 0 {
		setTip("没有可发送的文件", 2)
		return
	}
	ui.queue = append(ui.queue, items...)
	var sz int64
	for _, it := range items {
		sz += it.Size
	}
	setTip(fmt.Sprintf("已加入 %d 个文件 · %s", len(items), humanBytes(sz)), 0)
}

func setTip(s string, kind int) {
	ui.tip = s
	ui.tipKind = kind
}

// ---------------- 设置面板（只读） ----------------

// 从 map 里安全取标量，缺字段时回落默认值
func mapStr(m map[string]any, k, def string) string {
	if m == nil {
		return def
	}
	if v, ok := m[k].(string); ok && v != "" {
		return v
	}
	return def
}

func mapBool(m map[string]any, k string, def bool) bool {
	if m == nil {
		return def
	}
	if v, ok := m[k].(bool); ok {
		return v
	}
	return def
}

func mapInt(m map[string]any, k string, def int) int {
	if m == nil {
		return def
	}
	if v, ok := m[k].(float64); ok {
		return int(v)
	}
	return def
}

func proxySub(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	if p, ok := m["proxy"].(map[string]any); ok {
		return p
	}
	return nil
}

func onOff(b bool) string {
	if b {
		return "开"
	}
	return "关"
}

func yesNo(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

// openConfigFile 打开配置文件；文件还不存在时打开它所在的目录
func openConfigFile() {
	p := ui.cfgPath
	if p == "" {
		setTip("配置文件位置未知", 2)
		return
	}
	if _, err := os.Stat(p); err == nil {
		openPath(p)
		setTip("已用系统默认程序打开配置文件", 0)
		return
	}
	openPath(filepath.Dir(p))
	setTip("配置文件尚未创建，已打开所在目录", 0)
}

func drawSettings(w, h int) {
	fill(0, 0, w, h, 0x05080F)
	bw, bh := 620, 700
	bx, by := (w-bw)/2, (h-bh)/2
	roundRect(bx, by, bw, bh, 16, cPanel)
	text(bx+24, by+34, "设置", 15, true, cText)
	text(bx+24, by+56, "配置文件由内核启动时读取；此处只做查看，改动请直接编辑文件后重启。", 10, false, cMuted2)

	lx, vx := bx+24, bx+150
	ry := by + 84
	row := func(label, val string, strong bool) {
		text(lx, ry, label, 12, false, cMuted)
		c := cText
		if strong {
			c = cAccent
		}
		text(vx, ry, ellipsis(val, 12, false, bw-170), 12, false, c)
		ry += 26
	}
	section := func(title string) {
		ry += 8
		text(lx, ry, title, 11, true, cMuted2)
		fill(lx, ry+9, bw-48, 1, cLine)
		ry += 28
	}

	cfg, eff := ui.cfg, ui.cfgEff
	name := mapStr(cfg, "name", mapStr(eff, "name", ui.meName))
	port := mapInt(cfg, "port", mapInt(eff, "port", 8778))
	dir := mapStr(cfg, "save_dir", mapStr(eff, "dir", ui.saveDir))
	auto := mapBool(cfg, "auto_accept", mapBool(eff, "auto_accept", ui.auto))
	timeout := mapInt(cfg, "ask_timeout", mapInt(eff, "ask_timeout", 120))
	disco := mapBool(cfg, "auto_discover", true)
	multi := mapStr(cfg, "multicast_addr", "239.255.77.77:8777")
	proxy := proxySub(cfg)
	mode := mapStr(proxy, "mode", "none")
	modeTxt := "不使用代理"
	switch mode {
	case "system":
		modeTxt = "跟随系统代理"
	case "custom":
		modeTxt = "自定义代理"
	}
	url := mapStr(proxy, "url", "—")
	bypass := mapBool(proxy, "bypass_lan", true)
	peers := 0
	if arr, ok := cfg["saved_peers"].([]any); ok {
		peers = len(arr)
	}

	section("基本")
	row("机器名称", name, false)
	row("监听端口", fmt.Sprintf("%d（改动需重启）", port), false)
	section("接收")
	row("接收目录", dir, false)
	row("自动接收", onOff(auto), false)
	row("确认超时", fmt.Sprintf("%d 秒", timeout), false)
	section("发现")
	row("自动发现", onOff(disco), false)
	row("组播地址", multi, false)
	row("已保存设备", fmt.Sprintf("%d 台", peers), false)
	section("网络代理")
	row("代理模式", modeTxt, false)
	row("代理地址", url, false)
	row("局域网直连", yesNo(bypass), false)

	// 配置文件位置
	sy := by + bh - 116
	fill(bx+24, sy-14, bw-48, 1, cLine)
	text(bx+24, sy+6, "配置文件", 11, true, cMuted2)
	src := "内置默认值"
	if ui.cfgSrc == "file" {
		src = "已从文件读取"
	} else if ui.cfgPath != "" {
		src = "内置默认值（文件尚未创建）"
	}
	text(bx+24, sy+26, ellipsis(ui.cfgPath, 11, false, bw-48), 11, false, cText)
	text(bx+24, sy+44, src, 10, false, cMuted2)

	openBtn := gRect{X: bx + bw - 306, Y: by + bh - 52, W: 130, H: 34}
	closeBtn := gRect{X: bx + bw - 162, Y: by + bh - 52, W: 118, H: 34}
	ui.btn.cfgOpen.r = openBtn
	ui.btn.cfgClose.r = closeBtn

	oh := inRect(openBtn.X, openBtn.Y, openBtn.W, openBtn.H)
	roundRect(openBtn.X, openBtn.Y, openBtn.W, openBtn.H, 9, pick(oh, 0x24406E, cPanel2))
	t1 := "打开配置文件"
	text(openBtn.X+(openBtn.W-measure(t1, 12, false))/2, openBtn.Y+22, t1, 12, false, pick(oh, cText, cMuted))

	ch := inRect(closeBtn.X, closeBtn.Y, closeBtn.W, closeBtn.H)
	roundRect(closeBtn.X, closeBtn.Y, closeBtn.W, closeBtn.H, 9, pick(ch, 0x24406E, cPanel2))
	t2 := "关闭"
	text(closeBtn.X+(closeBtn.W-measure(t2, 12, true))/2, closeBtn.Y+22, t2, 12, true, cText)
}

func handleClick(x, y int) {
	if ui.settings {
		if ui.btn.cfgOpen.r.hit(x, y) {
			openConfigFile()
			return
		}
		if ui.btn.cfgClose.r.hit(x, y) || ui.btn.gear.r.hit(x, y) {
			ui.settings = false
			return
		}
		return
	}
	if ui.picking {
		for _, h := range ui.pickHits {
			if h.r.hit(x, y) {
				ui.pickSel = h.i
				return
			}
		}
		if ui.btn.pickUp.r.hit(x, y) {
			np := filepath.Dir(ui.pickPath)
			if np != ui.pickPath {
				ui.pickPath = np
				loadPickDirs(np)
			}
			return
		}
		if ui.btn.pickOK.r.hit(x, y) {
			// 选定：当前浏览到的目录就是保存位置
			ui.offerDir = ui.pickPath
			ui.picking = false
			return
		}
		if ui.btn.reject.r.hit(x, y) {
			ui.picking = false
			return
		}
		// 双击进入子目录；单击第一下选中
		return
	}

	if ui.offerIdx >= 0 && ui.offerIdx < len(ui.offers) {
		if ui.btn.choose.r.hit(x, y) {
			ui.picking = true
			if ui.pickPath == "" {
				if ui.offerDir != "" {
					ui.pickPath = ui.offerDir
				} else if ui.saveDir != "" {
					ui.pickPath = ui.saveDir
				} else {
					ui.pickPath, _ = os.UserHomeDir()
				}
			}
			loadPickDirs(ui.pickPath)
			return
		}
		if ui.btn.accept.r.hit(x, y) {
			dir := ui.offerDir
			if dir == "" {
				dir = ui.pickPath
			}
			decideOffer(true, dir)
			return
		}
		if ui.btn.reject.r.hit(x, y) {
			decideOffer(false, "")
			return
		}
		return
	}

	if ui.btn.quit.r.hit(x, y) {
		quitApp()
		return
	}
	if ui.btn.gear.r.hit(x, y) {
		ui.settings = true
		go func() { refreshConfig(); needRender() }()
		return
	}
	for _, h := range ui.peerHits {
		if h.r.hit(x, y) {
			ui.sel = h.i
			return
		}
	}
	if ui.btn.add.r.hit(x, y) {
		dialogAddPeer()
		return
	}
	for _, h := range ui.queueHits {
		g := groups()
		if h.i < len(g) && h.r.hit(x, y) {
			// 点右侧 ✕ 删除整组，点其它位置不处理
			if x > h.r.X+h.r.W-32 {
				grp := g[h.i]
				ui.queue = filterOut(ui.queue, grp.Items)
			}
			return
		}
	}
	if ui.btn.send.r.hit(x, y) {
		go sendQueue()
		return
	}
	if ui.btn.auto.r.hit(x, y) {
		ui.auto = !ui.auto
		go func() { jsonPost("/api/config", map[string]any{"auto_accept": ui.auto}) }()
		return
	}
	if ui.btn.open.r.hit(x, y) {
		go func() { jsonPost("/api/reveal", map[string]any{}) }()
		return
	}
}

func filterOut(all []gItem, del []gItem) []gItem {
	rm := map[string]bool{}
	for _, d := range del {
		rm[d.Abs+"|"+d.Rel] = true
	}
	out := all[:0]
	for _, a := range all {
		if !rm[a.Abs+"|"+a.Rel] {
			out = append(out, a)
		}
	}
	return out
}

func decideOffer(accept bool, dir string) {
	if ui.offerIdx < 0 || ui.offerIdx >= len(ui.offers) {
		return
	}
	o := ui.offers[ui.offerIdx]
	id, _ := o["offer_id"].(string)
	body := map[string]any{"offer_id": id, "action": "reject"}
	if accept {
		body["action"] = "accept"
		if strings.TrimSpace(dir) != "" {
			body["dir"] = dir
		}
	}
	res := jsonPost("/api/decision", body)
	if dbg := os.Getenv("QP_GUI_DEBUG"); dbg != "" {
		f, _ := os.OpenFile(dbg+".decide", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if f != nil {
			b, _ := json.Marshal(body)
			r, _ := json.Marshal(res)
			fmt.Fprintf(f, "body=%s res=%s\n", b, r)
			f.Close()
		}
	}
	ui.offerIdx = -1
	ui.offers = nil
	ui.offerDir = ""
	ui.picking = false
	if e, ok := res["error"].(string); ok && e != "" {
		setTip("处理失败: "+e, 2)
	}
}

func dialogAddPeer() {
	// 简化：使用 xmessage 不可靠，这里用内置输入提示（借用 /api/addpeer 需要地址）
	// 没有输入框组件时，退化为提示用户用命令行
	setTip("请用命令行添加：qp add <IP:端口>", 0)
}

// ---------------- 发送 ----------------

func sendQueue() {
	if ui.sending || len(ui.queue) == 0 || ui.sel < 0 || ui.sel >= len(ui.peers) {
		return
	}
	p := ui.peers[ui.sel]
	files := append([]gItem(nil), ui.queue...)
	var total int64
	for _, f := range files {
		total += f.Size
	}
	if total == 0 {
		total = 1
	}
	ui.sending = true
	ui.progress = 0
	setTip("正在请求对方接收…", 0)
	needRender()

	host := fmt.Sprintf("%s:%d", p.IP, p.Port)
	type of struct {
		Name string `json:"name"`
		Path string `json:"path"`
		Size int64  `json:"size"`
	}
	req := map[string]any{
		"from": map[string]any{"id": selfID, "name": ui.meName, "os": "linux"},
	}
	var arr []of
	for _, f := range files {
		arr = append(arr, of{Name: filepath.Base(f.Abs), Path: f.Rel, Size: f.Size})
	}
	req["files"] = arr
	body, _ := json.Marshal(req)

	r, err := httpPostJSON("http://"+host+"/api/offer", body, 130*time.Second)
	if err != nil {
		ui.sending = false
		setTip("无法连接对方设备", 2)
		needRender()
		return
	}
	var off struct {
		OK      bool   `json:"ok"`
		OfferID string `json:"offer_id"`
		Error   string `json:"error"`
		Files   []struct {
			Path   string `json:"path"`
			Offset int64  `json:"offset"`
		} `json:"files"`
	}
	_ = json.Unmarshal(r, &off)
	if !off.OK {
		ui.sending = false
		msg := off.Error
		if msg == "" {
			msg = "对方未接受"
		}
		setTip(msg, 2)
		needRender()
		return
	}
	resume := map[string]int64{}
	for _, f := range off.Files {
		resume[f.Path] = f.Offset
	}

	var done int64
	for _, f := range files {
		start := resume[f.Rel]
		if start > f.Size {
			start = 0
		}
		if f.Size > 0 && start >= f.Size {
			done += f.Size
			continue
		}
		base := done
		err := guiUpload("http://"+host, f, off.OfferID, start, func(sent int64) {
			ui.progress = float64(base+sent) / float64(total)
			setTip(fmt.Sprintf("正在发送 %s · %d%%", filepath.Base(f.Abs), int(ui.progress*100)), 0)
			needRender()
		})
		if err != nil {
			ui.sending = false
			setTip("传输中断："+filepath.Base(f.Abs)+" · "+err.Error(), 2)
			needRender()
			return
		}
		done += f.Size
	}
	ui.progress = 1
	ui.sending = false
	ui.queue = nil
	setTip(fmt.Sprintf("发送完成 · %d 个文件", len(files)), 1)
	needRender()
}

// ---------------- 数据刷新 ----------------

func refreshPeers() {
	var r struct {
		Peers []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			OS   string `json:"os"`
			IP   string `json:"ip"`
			Port int    `json:"port"`
		} `json:"peers"`
	}
	if jsonGet("/api/peers", &r) != nil {
		return
	}
	var out []gPeer
	selID := ""
	if ui.sel >= 0 && ui.sel < len(ui.peers) {
		selID = ui.peers[ui.sel].ID
	}
	for _, p := range r.Peers {
		out = append(out, gPeer{ID: p.ID, Name: p.Name, OS: p.OS, IP: p.IP, Port: p.Port})
	}
	ui.peers = out
	ui.sel = -1
	for i, p := range out {
		if p.ID == selID {
			ui.sel = i
		}
	}
	if ui.sel < 0 && len(out) > 0 {
		ui.sel = 0
	}
}

func refreshInfo() {
	var r struct {
		Name string `json:"name"`
		Port int    `json:"port"`
	}
	if jsonGet("/api/info", &r) == nil {
		ui.meName = r.Name
		ip := firstLANIP()
		ui.meAddr = fmt.Sprintf("%s:%d", ip, r.Port)
	}
}

func refreshConfig() {
	var r struct {
		AutoAccept   bool           `json:"auto_accept"`
		Dir          string         `json:"dir"`
		Port         int            `json:"port"`
		Config       map[string]any `json:"config"`
		ConfigPath   string         `json:"config_path"`
		ConfigSource string         `json:"config_source"`
		Effective    map[string]any `json:"effective"`
	}
	if jsonGet("/api/config", &r) == nil {
		ui.auto = r.AutoAccept
		ui.saveDir = r.Dir
		ui.cfg = r.Config
		ui.cfgPath = r.ConfigPath
		ui.cfgSrc = r.ConfigSource
		ui.cfgEff = r.Effective
	}
}

func refreshFiles() {
	var r struct {
		Files []map[string]any `json:"files"`
	}
	if jsonGet("/api/files", &r) == nil {
		ui.files = r.Files
	}
}

func pollOffers() {
	var r struct {
		Offers []map[string]any `json:"offers"`
	}
	if jsonGet("/api/offers", &r) != nil {
		return
	}
	if len(r.Offers) == 0 {
		if ui.offerIdx >= 0 && !ui.picking {
			ui.offerIdx = -1
			ui.offers = nil
			needRender()
		}
		return
	}
	id, _ := r.Offers[0]["offer_id"].(string)
	if id == ui.offerUID {
		return
	}
	ui.offerUID = id
	ui.offers = r.Offers
	ui.offerIdx = 0
	ui.offerDir = ""
	ui.picking = false
	needRender()
	// 自检：自动按指定目录接收，验证「接收时选目录」整条链路
	if dir := os.Getenv("QP_GUI_AUTODIR"); dir != "" {
		go func() {
			time.Sleep(300 * time.Millisecond)
			ui.offerDir = dir
			decideOffer(true, dir)
		}()
	}
}

func firstLANIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() {
			if v4 := ipn.IP.To4(); v4 != nil {
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}

// ---------------- 主循环 ----------------

var needCh = make(chan struct{}, 1)

func needRender() {
	select {
	case needCh <- struct{}{}:
	default:
	}
}

var quitCh = make(chan struct{})

func quitApp() {
	select {
	case <-quitCh:
	default:
		close(quitCh)
	}
}

// runLinuxGUI 启动原生窗口；返回 nil 表示正常退出
func runLinuxGUI(w, h int) error {
	if rc := C.qp_init(C.int(w), C.int(h), C.CString("快鸽 · 局域网快传")); rc != 0 {
		return fmt.Errorf("无法连接 X 显示（$DISPLAY 未设置？）")
	}
	defer C.qp_close()

	go func() {
		for i := 0; i < 60; i++ {
			if coreBase() != "" {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		refreshInfo()
		refreshConfig()
		needRender()
		// 周期性刷新
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		n := 0
		for {
			select {
			case <-quitCh:
				return
			case <-t.C:
				if coreBase() == "" {
					continue
				}
				refreshPeers()
				refreshFiles()
				pollOffers()
				n++
				if n <= 3 || n%5 == 0 {
					refreshConfig()
					refreshInfo()
				}
				needRender()
			}
		}
	}()

	// 自检用：直接把指定目录当作拖入内容
	if src := os.Getenv("QP_GUI_SRC"); src != "" {
		if items, err := collectDropped([]string{src}); err == nil {
			ui.queue = append(ui.queue, items...)
		}
	}
	if sel := os.Getenv("QP_GUI_SEL"); sel != "" {
		// 自检用：按名字选中设备
		refreshPeers()
		for i, p := range ui.peers {
			if strings.Contains(p.Name, sel) {
				ui.sel = i
			}
		}
	}
	if os.Getenv("QP_UI_CHECK") == "1" {
		// 自检用：等内核就绪后直接打开设置面板，供截图核对
		go func() {
			for i := 0; i < 60; i++ {
				if coreBase() != "" {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			refreshConfig()
			refreshInfo()
			ui.settings = true
			needRender()
		}()
	}

	var ev C.qp_event
	render()
	for {
		select {
		case <-quitCh:
			return nil
		default:
		}
		if C.qp_poll(&ev) == 0 {
			// 没有输入事件时也要把后台刷新标记的重绘消费掉
			select {
			case <-needCh:
				render()
			default:
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if dbg := os.Getenv("QP_GUI_DEBUG"); dbg != "" {
			f, _ := os.OpenFile(dbg, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if f != nil {
				fmt.Fprintf(f, "ev type=%d x=%d y=%d btn=%d\n", int(ev._type), int(ev.x), int(ev.y), int(ev.button))
				f.Close()
			}
		}
		switch int(ev._type) {
		case 1, 6:
			needRender()
		case 2:
			ui.mouseX, ui.mouseY = int(ev.x), int(ev.y)
			if ui.picking {
				// 先判断是不是点按钮（选定/取消/上一级）
				if ui.btn.pickOK.r.hit(int(ev.x), int(ev.y)) || ui.btn.reject.r.hit(int(ev.x), int(ev.y)) || ui.btn.pickUp.r.hit(int(ev.x), int(ev.y)) {
					handleClick(int(ev.x), int(ev.y))
					needRender()
					continue
				}
				// 目录列表：单击选中，双击进入
				for _, hh := range ui.pickHits {
					if hh.r.hit(int(ev.x), int(ev.y)) {
						ui.pickSel = hh.i
						if ui.lastPickClickI == hh.i && time.Since(ui.lastPickAt) < 400*time.Millisecond {
							ui.pickPath = filepath.Join(ui.pickPath, ui.pickDirs[hh.i])
							loadPickDirs(ui.pickPath)
						}
						ui.lastPickClickI = hh.i
						ui.lastPickAt = time.Now()
					}
				}
			} else {
				handleClick(int(ev.x), int(ev.y))
			}
			needRender()
		case 4:
			ui.mouseX, ui.mouseY = int(ev.x), int(ev.y)
			needRender()
		case 5:
			if int(ev.button) == 9 { // Esc
				if ui.settings {
					ui.settings = false
					needRender()
				} else if ui.picking {
					ui.picking = false
					needRender()
				}
			}
		case 7:
			onDrop(C.GoString((*C.char)(unsafe.Pointer(&ev.uris[0]))))
			needRender()
		}
		select {
		case <-needCh:
			render()
		default:
		}
	}
}

// ---------------- 内核进程 ----------------

var selfID = ""

func loadSelfID() string {
	dir := filepath.Join(os.Getenv("HOME"), ".config", "QuickPigeon")
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "gui-selfid")
	if b, err := os.ReadFile(p); err == nil && len(b) > 3 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	id := hex.EncodeToString(buf)
	_ = os.WriteFile(p, []byte(id), 0o644)
	return id
}

// coreBinaryPath 找同目录下的 qp-core
func coreBinaryPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"qp-core", "quickpigeon-core"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func launchCore() (*exec.Cmd, error) {
	bin := coreBinaryPath()
	if bin == "" {
		return nil, fmt.Errorf("同目录下找不到 qp-core 内核")
	}
	cfg := filepath.Join(os.Getenv("HOME"), ".config", "QuickPigeon")
	_ = os.MkdirAll(cfg, 0o755)
	guiInstancePath = filepath.Join(cfg, "gui-instance.json")
	_ = os.Remove(guiInstancePath)
	// 不再写死端口：交给内核按配置文件/默认值决定，被占用时内核自己往后找
	cmd := exec.Command(bin, "-instance", guiInstancePath, "-no-open", "-parent-pid", strconv.Itoa(os.Getpid()))
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
