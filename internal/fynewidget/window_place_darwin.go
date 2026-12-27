//go:build darwin

package fynewidget

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

static CGFloat launcherClamp(CGFloat v, CGFloat lo, CGFloat hi) {
	if (v > hi) {
		v = hi;
	}
	return v < lo ? lo : v;
}

// launcherCascade — окно w на ступень ниже и в сторону от base. Ось Y у AppKit
// направлена вверх, frame.origin — левый нижний угол.
static void launcherCascade(uintptr_t w, uintptr_t base, int step) {
	NSWindow *win = (NSWindow *)w, *from = (NSWindow *)base;
	if (![from isVisible] || [from isMiniaturized]) {
		return; // главное окно спрятано: сдвигаться не от чего
	}
	NSScreen *screen = [from screen];
	if (screen == nil) {
		return;
	}
	NSRect area = [screen visibleFrame], b = [from frame], f = [win frame];
	// Край выглядывает слева и снизу (образец владельца 28.12.2026), даже если само
	// окно меньше base. Слева места нет — справа.
	const CGFloat edge = 155 + 30 * step, down = 70 + 30 * step, least = 60;
	CGFloat roomLeft = NSMinX(b) - NSMinX(area), roomRight = NSMaxX(area) - NSMaxX(b);
	CGFloat x = NSMinX(b) - edge;
	if (roomLeft < least && roomRight > roomLeft) {
		x = MAX(NSMinX(b), NSMaxX(b) - NSWidth(f)) + edge;
	}
	f.origin.x = launcherClamp(x, NSMinX(area), NSMaxX(area) - NSWidth(f));
	CGFloat y = MIN(NSMaxY(b) - NSHeight(f), NSMinY(b)) - down;
	f.origin.y = launcherClamp(y, NSMinY(area), NSMaxY(area) - NSHeight(f));
	[win setFrameOrigin:f.origin];
}

// launcherCovered — over стоит над w и закрывает больше половины его площади.
static int launcherCovered(uintptr_t w, uintptr_t over) {
	NSWindow *win = (NSWindow *)w, *top = (NSWindow *)over;
	if (![win isVisible] || [win isMiniaturized] || ![win isOnActiveSpace] ||
		![top isVisible] || [top isMiniaturized]) {
		return 0;
	}
	NSArray<NSWindow *> *order = [NSApp orderedWindows]; // от переднего к заднему
	NSUInteger at = [order indexOfObjectIdenticalTo:win], above = [order indexOfObjectIdenticalTo:top];
	if (at == NSNotFound || above == NSNotFound || above > at) {
		return 0;
	}
	NSRect f = [win frame], common = NSIntersectionRect(f, [top frame]);
	return NSWidth(common) * NSHeight(common) * 2 > NSWidth(f) * NSHeight(f);
}
*/
import "C"

import "fyne.io/fyne/v2/driver"

func nativeHandle(ctx any) uintptr {
	mc, _ := ctx.(driver.MacWindowContext)
	return mc.NSWindow
}

func nativeCascade(w, base uintptr, step int) {
	C.launcherCascade(C.uintptr_t(w), C.uintptr_t(base), C.int(step))
}

func nativeCovered(w, over uintptr) bool {
	return C.launcherCovered(C.uintptr_t(w), C.uintptr_t(over)) != 0
}
