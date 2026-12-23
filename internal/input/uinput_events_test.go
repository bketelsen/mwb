//go:build linux

package input

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"testing"
)

// newEventSink returns a regular temporary file (*os.File) that stands in
// for /dev/uinput, plus its path (string) used to read the injected bytes
// back.
func newEventSink(t *testing.T) (*os.File, string) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "uinput-events")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f, f.Name()
}

func readEventBytes(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeEvents(t *testing.T, raw []byte) []inputEvent {
	t.Helper()
	if len(raw)%eventSize != 0 {
		t.Fatalf("event stream is %d bytes, not a multiple of %d", len(raw), eventSize)
	}
	events := make([]inputEvent, 0, len(raw)/eventSize)
	for off := 0; off < len(raw); off += eventSize {
		var ev inputEvent
		if err := binary.Read(bytes.NewReader(raw[off:off+eventSize]), binary.LittleEndian, &ev); err != nil {
			t.Fatalf("decode event at byte %d: %v", off, err)
		}
		events = append(events, ev)
	}
	return events
}

// eventSize is the on-the-wire size of struct input_event: two 64-bit
// timestamps plus type, code and value.
const eventSize = 24

func TestMouseButtonEvents(t *testing.T) {
	tests := []struct {
		name string
		call func(*VirtualMouse) error
		code uint16
		val  int32
	}{
		{"down left", func(m *VirtualMouse) error { return m.ButtonDown(BTN_LEFT) }, BTN_LEFT, 1},
		{"down right", func(m *VirtualMouse) error { return m.ButtonDown(BTN_RIGHT) }, BTN_RIGHT, 1},
		{"down middle", func(m *VirtualMouse) error { return m.ButtonDown(BTN_MIDDLE) }, BTN_MIDDLE, 1},
		{"up left", func(m *VirtualMouse) error { return m.ButtonUp(BTN_LEFT) }, BTN_LEFT, 0},
		{"up right", func(m *VirtualMouse) error { return m.ButtonUp(BTN_RIGHT) }, BTN_RIGHT, 0},
		{"up middle", func(m *VirtualMouse) error { return m.ButtonUp(BTN_MIDDLE) }, BTN_MIDDLE, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newEventSink(t)
			m := &VirtualMouse{fd: f}
			if err := tc.call(m); err != nil {
				t.Fatalf("call: %v", err)
			}

			events := decodeEvents(t, readEventBytes(t, path))
			if len(events) != 2 {
				t.Fatalf("got %d events, want 2", len(events))
			}
			if events[0].Type != evKey || events[0].Code != tc.code || events[0].Value != tc.val {
				t.Errorf("event 0 = {type %#x, code %#x, value %d}, want {type %#x, code %#x, value %d}",
					events[0].Type, events[0].Code, events[0].Value, evKey, tc.code, tc.val)
			}
			if events[1].Type != evSyn || events[1].Code != 0 || events[1].Value != 0 {
				t.Errorf("event 1 = {type %#x, code %#x, value %d}, want one EV_SYN sync",
					events[1].Type, events[1].Code, events[1].Value)
			}
		})
	}
}

func TestMouseButtonDownExactBytes(t *testing.T) {
	f, path := newEventSink(t)
	m := &VirtualMouse{fd: f}
	if err := m.ButtonDown(BTN_LEFT); err != nil {
		t.Fatalf("ButtonDown: %v", err)
	}

	// 24-byte struct input_event in little endian: zeroed Sec/Usec,
	// type EV_KEY (1), code BTN_LEFT (0x110), value 1, then one
	// EV_SYN (0) with code and value 0.
	want := "000000000000000000000000000000000100100101000000" +
		"000000000000000000000000000000000000000000000000"
	got := hex.EncodeToString(readEventBytes(t, path))
	if got != want {
		t.Errorf("bytes = %s, want %s", got, want)
	}
}

func TestMouseWheelEvents(t *testing.T) {
	tests := []struct {
		name  string
		delta int32
	}{
		{"up", 1},
		{"down", -1},
		{"multi up", 5},
		{"multi down", -7},
		{"zero", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newEventSink(t)
			m := &VirtualMouse{fd: f}
			if err := m.Wheel(tc.delta); err != nil {
				t.Fatalf("Wheel(%d): %v", tc.delta, err)
			}

			events := decodeEvents(t, readEventBytes(t, path))
			if len(events) != 2 {
				t.Fatalf("got %d events, want 2", len(events))
			}
			if events[0].Type != evRel || events[0].Code != relWheel || events[0].Value != tc.delta {
				t.Errorf("event 0 = {type %#x, code %#x, value %d}, want {type %#x, code %#x, value %d}",
					events[0].Type, events[0].Code, events[0].Value, evRel, relWheel, tc.delta)
			}
			if events[1].Type != evSyn || events[1].Code != 0 || events[1].Value != 0 {
				t.Errorf("event 1 = {type %#x, code %#x, value %d}, want one EV_SYN sync",
					events[1].Type, events[1].Code, events[1].Value)
			}
		})
	}
}

func TestKeyboardEvents(t *testing.T) {
	tests := []struct {
		name string
		call func(*VirtualKeyboard) error
		code uint16
		val  int32
	}{
		{"down A", func(k *VirtualKeyboard) error { return k.KeyDown(KEY_A) }, KEY_A, 1},
		{"up A", func(k *VirtualKeyboard) error { return k.KeyUp(KEY_A) }, KEY_A, 0},
		{"down shift", func(k *VirtualKeyboard) error { return k.KeyDown(KEY_LEFTSHIFT) }, KEY_LEFTSHIFT, 1},
		{"up shift", func(k *VirtualKeyboard) error { return k.KeyUp(KEY_LEFTSHIFT) }, KEY_LEFTSHIFT, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newEventSink(t)
			k := &VirtualKeyboard{fd: f}
			if err := tc.call(k); err != nil {
				t.Fatalf("call: %v", err)
			}

			events := decodeEvents(t, readEventBytes(t, path))
			if len(events) != 2 {
				t.Fatalf("got %d events, want 2", len(events))
			}
			if events[0].Type != evKey || events[0].Code != tc.code || events[0].Value != tc.val {
				t.Errorf("event 0 = {type %#x, code %#x, value %d}, want {type %#x, code %#x, value %d}",
					events[0].Type, events[0].Code, events[0].Value, evKey, tc.code, tc.val)
			}
			if events[1].Type != evSyn || events[1].Code != 0 || events[1].Value != 0 {
				t.Errorf("event 1 = {type %#x, code %#x, value %d}, want one EV_SYN sync",
					events[1].Type, events[1].Code, events[1].Value)
			}
		})
	}
}

func TestMoveToWritesTwoAxesThenOneSync(t *testing.T) {
	f, path := newEventSink(t)
	m := &VirtualMouse{fd: f}
	if err := m.MoveTo(1000, 2000); err != nil {
		t.Fatalf("MoveTo: %v", err)
	}

	events := decodeEvents(t, readEventBytes(t, path))
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	want := []inputEvent{
		{Type: evAbs, Code: absX, Value: 1000},
		{Type: evAbs, Code: absY, Value: 2000},
		{Type: evSyn, Code: 0, Value: 0},
	}
	for i, w := range want {
		if events[i] != w {
			t.Errorf("event %d = %+v, want %+v", i, events[i], w)
		}
	}
}

func TestEventWritesPropagateErrors(t *testing.T) {
	// A closed file descriptor fails every write, so each public call must
	// return an error rather than swallow it.
	f, _ := newEventSink(t)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	m := &VirtualMouse{fd: f}
	k := &VirtualKeyboard{fd: f}

	calls := map[string]func() error{
		"ButtonDown": func() error { return m.ButtonDown(BTN_LEFT) },
		"ButtonUp":   func() error { return m.ButtonUp(BTN_LEFT) },
		"Wheel":      func() error { return m.Wheel(1) },
		"KeyDown":    func() error { return k.KeyDown(KEY_A) },
		"KeyUp":      func() error { return k.KeyUp(KEY_A) },
	}
	for name := range calls {
		if err := calls[name](); err == nil {
			t.Errorf("%s on a closed file returned nil error, want the write error", name)
		}
	}
}

// Distinct sentinel errors so a test can tell an event-write failure from a
// sync-write failure with errors.Is.
var (
	errEventWrite = errors.New("event write failed")
	errSyncWrite  = errors.New("sync write failed")
)

// failWriter is a recording io.Writer for writeEventAndSync: it records the
// bytes of every Write attempt and fails the attempt at index failAt (0-based,
// negative to never fail) with failErr. The failing attempt reports failN
// bytes written: zero by default, or a positive count smaller than the
// attempted event for a partial write.
type failWriter struct {
	attempts [][]byte
	failAt   int
	failErr  error
	failN    int
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.attempts = append(w.attempts, append([]byte(nil), p...))
	if len(w.attempts)-1 == w.failAt {
		return w.failN, w.failErr
	}
	return len(p), nil
}

// attemptedEvents decodes every Write attempt of w as input events, so tests
// compare the events actually attempted, not just the final bytes.
func attemptedEvents(t *testing.T, w *failWriter) []inputEvent {
	t.Helper()
	var events []inputEvent
	for i, raw := range w.attempts {
		attempt := decodeEvents(t, raw)
		if len(attempt) != 1 {
			t.Fatalf("write attempt %d is %d events, want 1", i, len(attempt))
		}
		events = append(events, attempt...)
	}
	return events
}

func TestMoveToWriteFailures(t *testing.T) {
	// moveTo writes ABS_X, then ABS_Y, then one EV_SYN. Each case fails one
	// write with a sentinel error and lists the exact ordered attempts: an
	// axis failure must stop MoveTo before any later write is attempted.
	const x, y = 1000, 2000
	tests := []struct {
		name    string
		failAt  int
		failN   int
		failErr error
		want    []inputEvent
	}{
		{
			name:    "x axis write partially written",
			failAt:  0,
			failN:   eventSize / 2,
			failErr: errEventWrite,
			want: []inputEvent{
				{Type: evAbs, Code: absX, Value: x},
			},
		},
		{
			name:    "y axis write partially written",
			failAt:  1,
			failN:   eventSize - 1,
			failErr: errEventWrite,
			want: []inputEvent{
				{Type: evAbs, Code: absX, Value: x},
				{Type: evAbs, Code: absY, Value: y},
			},
		},
		{
			name:    "x axis write fails",
			failAt:  0,
			failErr: errEventWrite,
			want: []inputEvent{
				{Type: evAbs, Code: absX, Value: x},
			},
		},
		{
			name:    "y axis write fails",
			failAt:  1,
			failErr: errEventWrite,
			want: []inputEvent{
				{Type: evAbs, Code: absX, Value: x},
				{Type: evAbs, Code: absY, Value: y},
			},
		},
		{
			name:    "sync write fails",
			failAt:  2,
			failErr: errSyncWrite,
			want: []inputEvent{
				{Type: evAbs, Code: absX, Value: x},
				{Type: evAbs, Code: absY, Value: y},
				{Type: evSyn, Code: 0, Value: 0},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &failWriter{failAt: tc.failAt, failErr: tc.failErr, failN: tc.failN}
			err := moveTo(w, x, y)
			if !errors.Is(err, tc.failErr) {
				t.Fatalf("error = %v, want %v", err, tc.failErr)
			}
			events := attemptedEvents(t, w)
			if len(events) != len(tc.want) {
				t.Fatalf("got %d write attempts, want %d: %+v", len(events), len(tc.want), events)
			}
			for i, ev := range tc.want {
				if events[i] != ev {
					t.Errorf("attempted event %d = %+v, want %+v", i, events[i], ev)
				}
			}
		})
	}
}

func TestWriteEventAndSyncFailures(t *testing.T) {
	t.Run("event write fails", func(t *testing.T) {
		w := &failWriter{failAt: 0, failErr: errEventWrite}
		err := writeEventAndSync(w, evKey, BTN_LEFT, 1)
		if !errors.Is(err, errEventWrite) {
			t.Fatalf("error = %v, want %v", err, errEventWrite)
		}
		events := attemptedEvents(t, w)
		if len(events) != 1 {
			t.Fatalf("got %d write attempts, want 1: no EV_SYN may be attempted after a failed event write", len(events))
		}
		want := inputEvent{Type: evKey, Code: BTN_LEFT, Value: 1}
		if events[0] != want {
			t.Errorf("attempted event = %+v, want %+v", events[0], want)
		}
	})

	t.Run("sync write fails", func(t *testing.T) {
		w := &failWriter{failAt: 1, failErr: errSyncWrite}
		err := writeEventAndSync(w, evRel, relWheel, 3)
		if !errors.Is(err, errSyncWrite) {
			t.Fatalf("error = %v, want %v", err, errSyncWrite)
		}
		events := attemptedEvents(t, w)
		if len(events) != 2 {
			t.Fatalf("got %d write attempts, want 2: the event then one EV_SYN", len(events))
		}
		want := []inputEvent{
			{Type: evRel, Code: relWheel, Value: 3},
			{Type: evSyn, Code: 0, Value: 0},
		}
		for i, ev := range want {
			if events[i] != ev {
				t.Errorf("attempted event %d = %+v, want %+v", i, events[i], ev)
			}
		}
	})

	t.Run("both writes succeed", func(t *testing.T) {
		w := &failWriter{failAt: -1}
		if err := writeEventAndSync(w, evKey, BTN_LEFT, 1); err != nil {
			t.Fatalf("writeEventAndSync: %v", err)
		}
		events := attemptedEvents(t, w)
		if len(events) != 2 {
			t.Fatalf("got %d write attempts, want 2", len(events))
		}
		want := []inputEvent{
			{Type: evKey, Code: BTN_LEFT, Value: 1},
			{Type: evSyn, Code: 0, Value: 0},
		}
		for i, ev := range want {
			if events[i] != ev {
				t.Errorf("attempted event %d = %+v, want %+v", i, events[i], ev)
			}
		}
	})
}
