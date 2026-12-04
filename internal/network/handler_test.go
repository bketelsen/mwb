// internal/network/handler_test.go
package network

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"testing"

	"github.com/bketelsen/mwb/internal/input"
	"github.com/bketelsen/mwb/internal/protocol"
)

// MockInputDevice records calls for testing.
type MockInputDevice struct {
	MouseMoves  []struct{ X, Y int32 }
	ButtonDowns []uint16
	ButtonUps   []uint16
	Wheels      []int32
	KeyDowns    []uint16
	KeyUps      []uint16
}

func (m *MockInputDevice) MoveTo(x, y int32) error {
	m.MouseMoves = append(m.MouseMoves, struct{ X, Y int32 }{x, y})
	return nil
}
func (m *MockInputDevice) ButtonDown(btn uint16) error {
	m.ButtonDowns = append(m.ButtonDowns, btn)
	return nil
}
func (m *MockInputDevice) ButtonUp(btn uint16) error {
	m.ButtonUps = append(m.ButtonUps, btn)
	return nil
}
func (m *MockInputDevice) Wheel(delta int32) error {
	m.Wheels = append(m.Wheels, delta)
	return nil
}
func (m *MockInputDevice) KeyDown(code uint16) error {
	m.KeyDowns = append(m.KeyDowns, code)
	return nil
}
func (m *MockInputDevice) KeyUp(code uint16) error {
	m.KeyUps = append(m.KeyUps, code)
	return nil
}

func TestHandleMouseMove(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.X = 32768
	pkt.Mouse.Y = 16384
	pkt.Mouse.DwFlags = protocol.WM_MOUSEMOVE

	h.HandlePacket(pkt)

	if len(mock.MouseMoves) != 1 {
		t.Fatalf("expected 1 move, got %d", len(mock.MouseMoves))
	}
	if mock.MouseMoves[0].X != 32768 || mock.MouseMoves[0].Y != 16384 {
		t.Errorf("move = (%d,%d), want (32768,16384)", mock.MouseMoves[0].X, mock.MouseMoves[0].Y)
	}
}

func TestHandleMouseMoveClampsToRange(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	// Windows sends one pixel past the edge when the cursor is pushed into a corner
	for _, tc := range []struct{ x, y, wantX, wantY int32 }{
		{-34, -60, 0, 0},
		{65569, 65595, 65535, 65535},
		{100, 200, 100, 200},
	} {
		pkt := &protocol.Packet{Type: protocol.Mouse}
		pkt.Mouse.X = tc.x
		pkt.Mouse.Y = tc.y
		pkt.Mouse.DwFlags = protocol.WM_MOUSEMOVE
		h.HandlePacket(pkt)

		got := mock.MouseMoves[len(mock.MouseMoves)-1]
		if got.X != tc.wantX || got.Y != tc.wantY {
			t.Errorf("move (%d,%d) = (%d,%d), want (%d,%d)", tc.x, tc.y, got.X, got.Y, tc.wantX, tc.wantY)
		}
	}
}

func TestClampAbs(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    int32
		want int32
	}{
		{"zero", 0, 0},
		{"maximum", 65535, 65535},
		{"below_zero", -1, 0},
		{"above_maximum", 65536, 65535},
		{"minimum_int32", math.MinInt32, 0},
		{"maximum_int32", math.MaxInt32, 65535},
		{"in_range", 32768, 32768},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampAbs(tc.v); got != tc.want {
				t.Errorf("clampAbs(%d) = %d, want %d", tc.v, got, tc.want)
			}
		})
	}
}

func TestHandleMouseMoveClampsMixedAxes(t *testing.T) {
	for _, tc := range []struct {
		name               string
		x, y, wantX, wantY int32
	}{
		{"x_in_range", 32768, 70000, 32768, 65535},
		{"y_in_range", -5, 16384, 0, 16384},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &MockInputDevice{}
			h := &Handler{Mouse: mock, Keyboard: mock}
			pkt := &protocol.Packet{Type: protocol.Mouse}
			pkt.Mouse.X = tc.x
			pkt.Mouse.Y = tc.y
			pkt.Mouse.DwFlags = protocol.WM_MOUSEMOVE

			h.HandlePacket(pkt)

			if len(mock.MouseMoves) != 1 {
				t.Fatalf("expected 1 move, got %d", len(mock.MouseMoves))
			}
			got := mock.MouseMoves[0]
			if got.X != tc.wantX || got.Y != tc.wantY {
				t.Errorf("move = (%d,%d), want (%d,%d)", got.X, got.Y, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestHandleMouseButtonClampsMove(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}
	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.X = -5
	pkt.Mouse.Y = 70000
	pkt.Mouse.DwFlags = protocol.WM_LBUTTONDOWN

	h.HandlePacket(pkt)

	if len(mock.MouseMoves) != 1 {
		t.Fatalf("expected 1 move, got %d", len(mock.MouseMoves))
	}
	if got := mock.MouseMoves[0]; got.X != 0 || got.Y != 65535 {
		t.Errorf("move = (%d,%d), want (0,65535)", got.X, got.Y)
	}
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_LEFT {
		t.Errorf("expected BTN_LEFT down, got %v", mock.ButtonDowns)
	}
}

func TestHandleMouseButtons(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_LBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_LEFT {
		t.Errorf("expected BTN_LEFT down, got %v", mock.ButtonDowns)
	}

	pkt.Mouse.DwFlags = protocol.WM_LBUTTONUP
	h.HandlePacket(pkt)
	if len(mock.ButtonUps) != 1 || mock.ButtonUps[0] != input.BTN_LEFT {
		t.Errorf("expected BTN_LEFT up, got %v", mock.ButtonUps)
	}
}

func TestHandleKeyboard(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	expectedCode, ok := input.VKToKeyCode(0x41)
	if !ok {
		t.Fatal("VKToKeyCode(0x41) should map VK_A")
	}

	// Key down: VK_A (0x41)
	pkt := &protocol.Packet{Type: protocol.Keyboard}
	pkt.Keyboard.WVk = 0x41
	pkt.Keyboard.DwFlags = 0

	h.HandlePacket(pkt)
	if len(mock.KeyDowns) != 1 || mock.KeyDowns[0] != expectedCode {
		t.Errorf("expected keycode %d down, got %v", expectedCode, mock.KeyDowns)
	}

	// Key up: VK_A with LLKHF_UP (0x80)
	pkt.Keyboard.DwFlags = protocol.LLKHF_UP
	h.HandlePacket(pkt)
	if len(mock.KeyUps) != 1 || mock.KeyUps[0] != expectedCode {
		t.Errorf("expected keycode %d up, got %v", expectedCode, mock.KeyUps)
	}
}

func TestHandleMouseWheel(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_MOUSEWHEEL
	pkt.Mouse.WheelDelta = 120

	h.HandlePacket(pkt)
	if len(mock.Wheels) != 1 || mock.Wheels[0] != 1 {
		t.Errorf("expected wheel=1, got %v", mock.Wheels)
	}
}

func TestHandleRightButton(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_RBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_RIGHT {
		t.Errorf("expected BTN_RIGHT down, got %v", mock.ButtonDowns)
	}
}

func TestHandleMiddleButton(t *testing.T) {
	mock := &MockInputDevice{}
	h := &Handler{Mouse: mock, Keyboard: mock}

	pkt := &protocol.Packet{Type: protocol.Mouse}
	pkt.Mouse.DwFlags = protocol.WM_MBUTTONDOWN
	h.HandlePacket(pkt)
	if len(mock.ButtonDowns) != 1 || mock.ButtonDowns[0] != input.BTN_MIDDLE {
		t.Errorf("expected BTN_MIDDLE down, got %v", mock.ButtonDowns)
	}
}

// orderedDevice records each mouse and keyboard call in the order it arrives,
// and can fail a move or a button call, so a test can see what follows it.
type orderedDevice struct {
	events  []string
	moveErr error
	downErr error
	upErr   error
}

func (d *orderedDevice) MoveTo(x, y int32) error {
	d.events = append(d.events, fmt.Sprintf("move(%d,%d)", x, y))
	return d.moveErr
}

func (d *orderedDevice) ButtonDown(button uint16) error {
	d.events = append(d.events, fmt.Sprintf("down(%d)", button))
	return d.downErr
}

func (d *orderedDevice) ButtonUp(button uint16) error {
	d.events = append(d.events, fmt.Sprintf("up(%d)", button))
	return d.upErr
}

func (d *orderedDevice) Wheel(delta int32) error {
	d.events = append(d.events, fmt.Sprintf("wheel(%d)", delta))
	return nil
}

func (d *orderedDevice) KeyDown(code uint16) error {
	d.events = append(d.events, fmt.Sprintf("keydown(%d)", code))
	return nil
}

func (d *orderedDevice) KeyUp(code uint16) error {
	d.events = append(d.events, fmt.Sprintf("keyup(%d)", code))
	return nil
}

// mouseButtonCases are the six button messages and the call each must make.
func mouseButtonCases() []struct {
	name  string
	flags int32
	down  bool
	want  string
} {
	return []struct {
		name  string
		flags int32
		down  bool
		want  string
	}{
		{"left down", protocol.WM_LBUTTONDOWN, true, fmt.Sprintf("down(%d)", input.BTN_LEFT)},
		{"left up", protocol.WM_LBUTTONUP, false, fmt.Sprintf("up(%d)", input.BTN_LEFT)},
		{"right down", protocol.WM_RBUTTONDOWN, true, fmt.Sprintf("down(%d)", input.BTN_RIGHT)},
		{"right up", protocol.WM_RBUTTONUP, false, fmt.Sprintf("up(%d)", input.BTN_RIGHT)},
		{"middle down", protocol.WM_MBUTTONDOWN, true, fmt.Sprintf("down(%d)", input.BTN_MIDDLE)},
		{"middle up", protocol.WM_MBUTTONUP, false, fmt.Sprintf("up(%d)", input.BTN_MIDDLE)},
	}
}

// errorRecorder is a test-only slog.Handler that keeps every record it is given.
type errorRecorder struct {
	records []slog.Record
}

func (r *errorRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (r *errorRecorder) Handle(_ context.Context, rec slog.Record) error {
	r.records = append(r.records, rec.Clone())
	return nil
}

func (r *errorRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }

func (r *errorRecorder) WithGroup(string) slog.Handler { return r }

// captureSlog installs a recorder as the default logger for the test and
// returns it. The prior global logger is restored with t.Cleanup. Tests that
// use it must not run in parallel.
func captureSlog(t *testing.T) *errorRecorder {
	t.Helper()
	rec := &errorRecorder{}
	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return rec
}

// wantSingleError asserts the recorder holds exactly one ERROR record, with
// the given message and the original error object in its "err" attribute.
func wantSingleError(t *testing.T, rec *errorRecorder, msg string, wantErr error) {
	t.Helper()
	var n int
	for _, r := range rec.records {
		if r.Level != slog.LevelError {
			continue
		}
		n++
		if r.Message != msg {
			t.Errorf("error record message = %q, want %q", r.Message, msg)
		}
		var v slog.Value
		found := false
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "err" {
				v, found = a.Value, true
				return false
			}
			return true
		})
		if !found {
			t.Error(`error record has no "err" attribute`)
			continue
		}
		got, isErr := v.Any().(error)
		// Exact identity with the sentinel: a wrapped or look-alike error
		// must not pass, so compare the error objects themselves.
		if !isErr || got != wantErr {
			t.Errorf(`error record "err" = %v, want %v`, v.Any(), wantErr)
		}
	}
	if n != 1 {
		t.Fatalf("got %d ERROR records, want exactly 1: %v", n, rec.records)
	}
}

// A button message moves the cursor once, to the clamped point, and only then
// presses or releases its button.
func TestHandleMouseButtonMovesFirstToClampedPoint(t *testing.T) {
	for _, tc := range mouseButtonCases() {
		t.Run(tc.name, func(t *testing.T) {
			device := &orderedDevice{}
			h := &Handler{Mouse: device, Keyboard: device}

			pkt := &protocol.Packet{Type: protocol.Mouse}
			pkt.Mouse.X = -5
			pkt.Mouse.Y = 70000
			pkt.Mouse.DwFlags = tc.flags

			h.HandlePacket(pkt)

			want := []string{"move(0,65535)", tc.want}
			if len(device.events) != len(want) {
				t.Fatalf("events = %v, want %v", device.events, want)
			}
			for i := range want {
				if device.events[i] != want[i] {
					t.Fatalf("events = %v, want %v", device.events, want)
				}
			}
		})
	}
}

// A failed move logs the error and skips the button, for every button message.
func TestHandleMouseButtonMoveFailureSkipsTheButton(t *testing.T) {
	for _, tc := range mouseButtonCases() {
		t.Run(tc.name, func(t *testing.T) {
			moveErr := errors.New("inject failed")
			device := &orderedDevice{moveErr: moveErr}
			h := &Handler{Mouse: device, Keyboard: device}
			rec := captureSlog(t)

			pkt := &protocol.Packet{Type: protocol.Mouse}
			pkt.Mouse.X = 10
			pkt.Mouse.Y = 20
			pkt.Mouse.DwFlags = tc.flags

			h.HandlePacket(pkt)

			if len(device.events) != 1 || device.events[0] != "move(10,20)" {
				t.Fatalf("events = %v, want only the move", device.events)
			}
			wantSingleError(t, rec, "mouse input error", moveErr)
		})
	}
}

// A button failure after a successful move logs the button error, for every
// button message: the move happened, then the correct button call failed.
func TestHandleMouseButtonFailureAfterMoveLogsError(t *testing.T) {
	for i, tc := range mouseButtonCases() {
		t.Run(tc.name, func(t *testing.T) {
			// A distinct sentinel per case, so a wrong call or a wrong
			// error object in the record cannot pass.
			buttonErr := fmt.Errorf("button inject failed (%d)", i)
			device := &orderedDevice{}
			if tc.down {
				device.downErr = buttonErr
			} else {
				device.upErr = buttonErr
			}
			h := &Handler{Mouse: device, Keyboard: device}
			rec := captureSlog(t)

			pkt := &protocol.Packet{Type: protocol.Mouse}
			pkt.Mouse.X = 10
			pkt.Mouse.Y = 20
			pkt.Mouse.DwFlags = tc.flags

			h.HandlePacket(pkt)

			want := []string{"move(10,20)", tc.want}
			if len(device.events) != len(want) {
				t.Fatalf("events = %v, want %v", device.events, want)
			}
			for i := range want {
				if device.events[i] != want[i] {
					t.Fatalf("events = %v, want %v", device.events, want)
				}
			}
			wantSingleError(t, rec, "mouse input error", buttonErr)
		})
	}
}
