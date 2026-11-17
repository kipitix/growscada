//go:build js && wasm

package draglist

import "syscall/js"

// installPointer starts the pointer drag of the rows of the list whose root
// carries data-<prefix>="rootID" and returns the function that removes it
// (task 82, task 93). The gesture is plain JavaScript: it lifts the row whose
// handle was pressed, marks where a drop would land, scrolls the list near its
// edges, and calls onDrop(from, to) once, with positions in the list as the
// page shows it. The listener lives on the document and finds the list on
// every gesture, so a page that draws its list only on one of its screens, or
// changes it, needs no new installation.
func installPointer(prefix, rootID string, onDrop func(from, to int)) func() {
	drop := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) >= 2 {
			onDrop(args[0].Int(), args[1].Int())
		}
		return nil
	})
	install := js.Global().Get("Function").New("prefix", "rootID", "onDrop", pointerJS)
	release := install.Invoke(prefix, rootID, drop)
	return func() {
		if release.Type() == js.TypeFunction {
			release.Invoke()
		}
		drop.Release()
	}
}

// pointerJS is the page's gesture. It is a function body, not a string of Go
// interop calls: the whole gesture — the long-lived listener, the throttling of
// the moves, the scrolling — stays in the browser, and only the drop crosses
// into Go.
const pointerJS = `
var from = -1, to = -1, pointerId = null, dragged = null, rows = null;

function list() {
	var root = document.querySelector('[data-' + prefix + '="' + rootID + '"]');
	if (!root) { return null; }
	return root.querySelector('[data-' + prefix + '-rows]');
}

function rowEls() {
	if (!rows) { return []; }
	return Array.prototype.slice.call(rows.querySelectorAll('[data-' + prefix + '-row]'));
}

function indexAt(y) {
	var list = rowEls();
	if (!list.length) { return 0; }
	for (var i = 0; i < list.length; i++) {
		var r = list[i].getBoundingClientRect();
		if (y < r.top + r.height / 2) { return i; }
	}
	return list.length - 1;
}

function autoScroll(y) {
	var box = rows.getBoundingClientRect();
	if (y < box.top + 60) { rows.scrollTop -= 14; }
	else if (y > box.bottom - 60) { rows.scrollTop += 14; }
}

function markDrop(target) {
	rowEls().forEach(function (el, i) {
		if (i === target && i !== from) { el.classList.add('is-drop'); }
		else { el.classList.remove('is-drop'); }
	});
}

function onDown(e) {
	// A gesture that never saw its pointerup (a capture that failed and a
	// release outside the list) must not swallow every later touch.
	if (pointerId !== null) { stop(); }
	var grip = e.target && e.target.closest ? e.target.closest('[data-' + prefix + '-grip]') : null;
	if (!grip) { return; }
	var row = grip.closest('[data-' + prefix + '-row]');
	if (!row) { return; }
	var box = list();
	if (!box) { return; }
	// The rows are the list's children of the moment: the gesture keeps the
	// box it started in, so a redraw mid-drag does not mix two lists.
	rows = box;
	var items = Array.prototype.slice.call(rows.querySelectorAll('[data-' + prefix + '-row]'));
	var index = items.indexOf(row);
	if (index < 0) { return; }
	e.preventDefault();
	from = index;
	to = index;
	dragged = row;
	pointerId = e.pointerId;
	row.classList.add('is-dragging');
	if (navigator.vibrate) { navigator.vibrate(10); }
	try { rows.setPointerCapture(pointerId); } catch (err) { /* very old browsers */ }
	// The window hears the release even when the pointer leaves the list and
	// the capture did not take.
	window.addEventListener('pointermove', onMove);
	window.addEventListener('pointerup', onUp);
	window.addEventListener('pointercancel', onCancel);
}

function onMove(e) {
	if (pointerId === null || e.pointerId !== pointerId) { return; }
	e.preventDefault();
	autoScroll(e.clientY);
	var target = indexAt(e.clientY);
	if (target === to) { return; }
	to = target;
	markDrop(to);
}

function onUp(e) {
	if (pointerId === null) { return; }
	var target = to, start = from;
	stop();
	from = -1;
	to = -1;
	if (target >= 0 && target !== start) { onDrop(start, target); }
}

function onCancel() {
	stop();
	from = -1;
	to = -1;
}

function stop() {
	if (rows && pointerId !== null) {
		try { rows.releasePointerCapture(pointerId); } catch (err) { /* already gone */ }
	}
	pointerId = null;
	window.removeEventListener('pointermove', onMove);
	window.removeEventListener('pointerup', onUp);
	window.removeEventListener('pointercancel', onCancel);
	if (dragged) { dragged.classList.remove('is-dragging'); }
	dragged = null;
	if (rows) {
		Array.prototype.slice.call(rows.querySelectorAll('[data-' + prefix + '-row]')).forEach(function (el) { el.classList.remove('is-drop'); });
	}
	rows = null;
}

document.addEventListener('pointerdown', onDown, { passive: false });
return function () {
	document.removeEventListener('pointerdown', onDown);
	stop();
};
`
